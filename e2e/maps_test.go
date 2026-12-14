package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// maps copies a sysdef, starts `sysdef maps` on it and opens a browser tab. Nothing is loaded yet.
func maps(t *testing.T, sysdef string) *page {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", filepath.FromSlash(sysdef)))); err != nil {
		t.Fatal(err)
	}
	srv := exec.Command(bin, "maps", "--no-open", root)
	out, _ := srv.StdoutPipe()
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Process.Kill(); srv.Wait() })
	url, _ := bufio.NewReader(out).ReadString('\n')

	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.WindowSize(1440, 900), chromedp.StartTimeout(2*time.Minute))
	if os.Getenv("GITHUB_ACTIONS") != "" {
		opts = append(opts, chromedp.NoSandbox) // see open() in reader_test.go
	}
	actx, cancelA := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelC := chromedp.NewContext(actx)
	t.Cleanup(func() { cancelC(); cancelA() })
	p := &page{t: t, ctx: ctx, url: strings.TrimSpace(url), root: root}
	if err := chromedp.Do(ctx); err != nil {
		t.Fatal(err)
	}
	note := func(s string) { p.mu.Lock(); p.problems = append(p.problems, s); p.mu.Unlock() }
	chromedp.Listen(ctx, func(ev any) {
		switch ev := ev.(type) {
		case *runtime.EventExceptionThrown:
			msg := ev.ExceptionDetails.Text
			if ev.ExceptionDetails.Exception != nil {
				msg += " " + ev.ExceptionDetails.Exception.Description
			}
			note("exception: " + msg)
		case *runtime.EventConsoleAPICalled:
			if ev.Type == runtime.ConsoleAPICalledTypeError {
				note("console.error")
			}
		case *network.EventResponseReceived:
			if ev.Response.Status >= 400 {
				note(fmt.Sprintf("%d %s", ev.Response.Status, ev.Response.URL))
			}
		}
	})
	return p
}

// show loads one map and waits until it has drawn its top bar with the layer switch.
func (p *page) show(path string) {
	p.t.Helper()
	p.do(chromedp.Navigate(p.url+path), chromedp.WaitVisible(chromedp.CSS(".sg-layer button.on")))
}

// took returns what the page has complained about since the last call.
func (p *page) took() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.problems
	p.problems = nil
	return out
}

// view is the part of a sysdef one layer shows, worked out here from model.json
// by the rule the maps state: what the layer defines, plus whatever its references name.
type view struct {
	owner map[string]string // every unit and actor in view -> its owner ("" for the root)
	links map[[2]string]int // references between two different nodes, by (from, to)
}

func viewOf(t *testing.T, p *page, layer string) view {
	t.Helper()
	res, err := http.Get(p.url + "model.json")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var m struct {
		Entities map[string]struct {
			Kind   string
			Owner  *string
			Layers map[string]struct{ Kind string }
		}
		Refs []struct{ Src, Layer, Target string }
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	in := map[string]bool{}
	keep := func(f string) {
		for f != "" {
			in[f] = true
			e := m.Entities[f]
			if e.Owner == nil {
				return
			}
			f = *e.Owner
		}
	}
	for f, e := range m.Entities {
		if _, ok := e.Layers[layer]; ok {
			in[f] = true
		}
		if e.Owner == nil {
			in[f] = true
		}
	}
	for _, r := range m.Refs {
		if _, ok := m.Entities[r.Target]; ok && r.Layer == layer {
			keep(r.Target)
		}
	}
	isNode := func(f string) bool {
		e := m.Entities[f]
		kind := e.Kind
		if l, ok := e.Layers[layer]; ok {
			kind = l.Kind
		}
		return in[f] && (kind == "unit" || kind == "actor")
	}
	nodeOf := func(f string) string {
		for f != "" && !isNode(f) {
			e, ok := m.Entities[f]
			if !ok || e.Owner == nil {
				return ""
			}
			f = *e.Owner
		}
		return f
	}
	v := view{owner: map[string]string{}, links: map[[2]string]int{}}
	for f, e := range m.Entities {
		if isNode(f) {
			if e.Owner != nil {
				v.owner[f] = nodeOf(*e.Owner)
			} else {
				v.owner[f] = ""
			}
		}
	}
	for _, r := range m.Refs {
		if r.Layer != layer {
			continue
		}
		a, b := nodeOf(r.Src), nodeOf(r.Target)
		if a != "" && b != "" && a != b {
			v.links[[2]string{a, b}]++
		}
	}
	return v
}

func (v view) within(f, anc string) bool {
	for ; f != ""; f = v.owner[f] {
		if f == anc {
			return true
		}
	}
	return false
}

// ends lists the nodes outside hub that anything inside hub refers to, or that refer to something inside it.
func (v view) ends(hub string) []string {
	set := map[string]bool{}
	for k := range v.links {
		ai, bi := v.within(k[0], hub), v.within(k[1], hub)
		if ai && !bi {
			set[k[1]] = true
		} else if bi && !ai {
			set[k[0]] = true
		}
	}
	var out []string
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// sides splits a hub's connections by direction: who refers into it, and whom it refers to.
func (v view) sides(hub string) (users, used []string) {
	in, out := map[string]bool{}, map[string]bool{}
	for k := range v.links {
		ai, bi := v.within(k[0], hub), v.within(k[1], hub)
		if ai && !bi {
			out[k[1]] = true
		} else if bi && !ai {
			in[k[0]] = true
		}
	}
	for f := range in {
		users = append(users, f)
	}
	for f := range out {
		used = append(used, f)
	}
	sort.Strings(users)
	sort.Strings(used)
	return
}

func (v view) parts(f string) []string {
	var out []string
	for c, o := range v.owner {
		if o == f {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

func sorted(p *page, expr string) []string {
	got := js[[]string](p, expr)
	sort.Strings(got)
	return got
}

// The neighbourhood view has four fixed places: owners above, parts below, what uses the
// unit on the left, what it uses on the right. Each must hold exactly what the layer says.
func TestTheNeighbourhoodPutsEveryConnectionInItsPlace(t *testing.T) {
	for _, layer := range []string{"hl", "fsl"} {
		t.Run(layer, func(t *testing.T) {
			p := maps(t, "examples/openclaw")
			p.show("m14-neighbourhood.html?layer=" + layer)
			v := viewOf(t, p, layer)
			check := func(focus string) {
				t.Helper()
				users, used := v.sides(focus)
				var owners []string
				for o := v.owner[focus]; o != ""; o = v.owner[o] {
					owners = append(owners, o)
				}
				sort.Strings(owners)
				for what, pair := range map[string][2][]string{
					"owners above":      {sorted(p, `[...document.querySelectorAll("#chain .anc")].map(e => e.dataset.go)`), owners},
					"parts below":       {sorted(p, `[...document.querySelectorAll(".kid")].map(e => e.dataset.kid)`), v.parts(focus)},
					"users on the left": {sorted(p, `[...new Set([...document.querySelectorAll("#colL .row")].map(e => e.dataset.o))]`), users},
					"used on the right": {sorted(p, `[...new Set([...document.querySelectorAll("#colR .row")].map(e => e.dataset.o))]`), used},
				} {
					if list(pair[0]) != list(pair[1]) {
						t.Errorf("%s, %s: the page shows\n  %v\nthe %s says\n  %v", focus, what, pair[0], layer, pair[1])
					}
				}
			}
			focus := func() string {
				return js[string](p, `new URLSearchParams(location.search).get("focus") || document.querySelector("#focus [data-src]").dataset.src`)
			}

			start := focus()
			if v.owner[start] != "OpenClaw" || len(v.parts(start)) == 0 {
				t.Fatalf("it starts on %q, want a top-level unit with parts", start)
			}
			check(start)

			// Standing on a part: the unit just left is now its owner, above.
			part := v.parts(start)[0]
			p.click(`.kid[data-kid="` + part + `"]`)
			p.do(chromedp.WaitVisible(chromedp.CSS(`#chain .anc[data-go="` + start + `"]`)))
			if got := focus(); got != part {
				t.Fatalf("after clicking the part %s the page stands on %s", part, got)
			}
			p.want("the layer stays in the address", `new URLSearchParams(location.search).get("layer") === "`+layer+`"`)
			check(part)

			p.do(chromedp.NavigateBack(), chromedp.WaitVisible(chromedp.CSS(`.kid[data-kid="`+part+`"]`)))
			if got := focus(); got != start {
				t.Errorf("Back returned to %s, want %s", got, start)
			}
			check(start)

			// A connection is a claim: its sentence is one click away.
			time.Sleep(600 * time.Millisecond) // the page ignores clicks while the move between units is animating
			p.click(`.side .row .sent`)
			p.do(chromedp.WaitVisible(chromedp.CSS("#sg-link.open .r")))
			p.want("the sentences behind a row open", `[...document.querySelectorAll("#sg-link .r .prose")].some(e => e.textContent.trim().length > 0)`)

			// Moving again before the last move has finished animating must not upset the page.
			js[bool](p, `(document.querySelector(".kid").click(), document.querySelector("#chain .anc").click(), true)`)
			time.Sleep(800 * time.Millisecond)
			if probs := p.took(); len(probs) > 0 {
				t.Errorf("moving twice in quick succession: %v", probs)
			}

			// The root has nothing outside it, and says so instead of showing empty columns.
			p.show("m14-neighbourhood.html?layer=" + layer + "&focus=OpenClaw")
			check("OpenClaw")
			p.want("the root explains its empty sides", `document.querySelectorAll("#colL .row, #colR .row").length === 0 && document.querySelector("#colL").innerText.trim().length > 20`)
			if probs := p.took(); len(probs) > 0 {
				t.Error(probs)
			}
		})
	}
}

// Every map must load and draw on any sysdef, in either layer, with nothing going wrong:
// a tiny one (kiosk), one with no actors or external systems (fileserver), and a larger one.
func TestEveryMapDrawsOnEverySysdefInBothLayers(t *testing.T) {
	names, _ := filepath.Glob("../internal/maps/web/m[0-9][0-9]-*.html")
	if len(names) < 20 {
		t.Fatalf("found only %d maps", len(names))
	}
	for _, sysdef := range []string{"testdata/kiosk", "examples/fileserver", "examples/openclaw"} {
		for _, layer := range []string{"hl", "fsl"} {
			t.Run(filepath.Base(sysdef)+"/"+layer, func(t *testing.T) {
				t.Parallel()
				p := maps(t, sysdef)
				for _, name := range names {
					name = filepath.Base(name)
					p.show(name + "?layer=" + layer)
					time.Sleep(700 * time.Millisecond) // layouts and opening animations finish
					if got := js[string](p, `document.querySelector(".sg-layer button.on").dataset.layer`); got != layer {
						t.Errorf("%s: shows layer %q, want %q", name, got, layer)
					}
					if !js[bool](p, `new URLSearchParams(location.search).get("layer") === "`+layer+`"`) {
						t.Errorf("%s: the address does not carry the layer", name)
					}
					text := js[string](p, `document.body.innerText`)
					if len(text) < 200 {
						t.Errorf("%s: the page is almost empty: %q", name, text)
					}
					for _, junk := range []string{"NaN", "undefined", "[object Object]"} {
						if strings.Contains(text, junk) {
							t.Errorf("%s: the page shows %q", name, junk)
						}
					}
					if js[bool](p, `!!document.querySelector('[d*="NaN"], [transform*="NaN"], [x="NaN"], [y="NaN"], [width="NaN"]')`) {
						t.Errorf("%s: a drawing has a position that is not a number", name)
					}
					if probs := p.took(); len(probs) > 0 {
						t.Errorf("%s: %v", name, probs)
					}
				}
			})
		}
	}
}

func TestTheLauncherOpensEveryMap(t *testing.T) {
	p := maps(t, "examples/openclaw")
	p.show("")
	p.want("the title names the system", `document.querySelector("h1").textContent === "Maps of OpenClaw"`)
	p.want("it starts on the intent", `document.querySelector(".sg-layer button.on").dataset.layer === "hl"`)
	names, _ := filepath.Glob("../internal/maps/web/m[0-9][0-9]-*.html")
	if got := js[int](p, `document.querySelectorAll("a.p:not(.missing)").length`); got != len(names) {
		t.Errorf("the launcher offers %d maps, the binary carries %d", got, len(names))
	}
	p.want("the plain views come first", `[...document.querySelectorAll("a.p")].slice(0, 2).map(a => a.getAttribute("href")).join(" ") === "m14-neighbourhood.html m25-tree.html"`)
	p.click(`a.p[href="m25-tree.html"]`)
	p.do(chromedp.WaitVisible(chromedp.CSS(".n.root")))
	p.want("the map opened in the same layer", `new URLSearchParams(location.search).get("layer") === "hl"`)
	if probs := p.took(); len(probs) > 0 {
		t.Error(probs)
	}
}

func list(xs []string) string { return strings.Join(xs, " ") }

func TestTheTreeIsOnlyATreeUntilAUnitIsPointedAt(t *testing.T) {
	p := maps(t, "examples/openclaw")
	p.show("m25-tree.html?layer=hl")
	v := viewOf(t, p, "hl")
	boxes := func() []string {
		got := js[[]string](p, `[...document.querySelectorAll(".n")].map(n => n.dataset.f)`)
		sort.Strings(got)
		return got
	}
	var want []string
	for f := range v.owner {
		want = append(want, f)
	}
	sort.Strings(want)
	if got := boxes(); list(got) != list(want) {
		t.Fatalf("the tree shows\n  %v\nthe HL has\n  %v", got, want)
	}
	p.want("every box sits under its owner", `[...document.querySelectorAll(".kids > .n")].every(n => n.parentElement.previousElementSibling.dataset.f === n.dataset.f.slice(0, n.dataset.f.lastIndexOf(".")))`)
	p.want("at rest there are no connections", `document.querySelectorAll("#wg path").length === 0 && !document.body.classList.contains("focus")`)

	const hub = "OpenClaw.Gateway"
	ends := v.ends(hub)
	if len(ends) < 3 {
		t.Fatalf("expected %s to have several connections, got %v", hub, ends)
	}
	p.click(`.n[data-f="` + hub + `"] .nm`)
	lit := js[[]string](p, `[...document.querySelectorAll(".n.lit")].map(n => n.dataset.f)`)
	sort.Strings(lit)
	if list(lit) != list(ends) {
		t.Errorf("pointing at %s lights\n  %v\nits connections are\n  %v", hub, lit, ends)
	}
	if got := js[int](p, `document.querySelectorAll("#wg path").length`); got != len(ends) {
		t.Errorf("%d spokes drawn, want one per connected unit (%d)", got, len(ends))
	}
	p.want("the hub and what it owns stay", `getComputedStyle(document.querySelector('.n[data-f="OpenClaw.Gateway"]')).opacity === "1" && [...document.querySelectorAll(".n.inside")].length > 0`)
	time.Sleep(300 * time.Millisecond) // the fade is a short transition
	p.want("everything else fades", `[...document.querySelectorAll(".n:not(.lit):not(.hub):not(.inside):not(.ctx)")].every(n => +getComputedStyle(n).opacity < 0.2)`)

	p.click(`.n[data-f="` + ends[0] + `"] .b`)
	p.do(chromedp.WaitVisible(chromedp.CSS("#sg-link.open .r")))
	p.want("a count opens the sentences behind that spoke", `document.querySelectorAll("#sg-link .r").length > 0 && [...document.querySelectorAll("#sg-link .r .prose")].every(e => e.textContent.trim().length > 0)`)

	p.do(chromedp.KeyEvent(kb.Escape))
	time.Sleep(200 * time.Millisecond)
	// The pointer is still over a box, so that box may stay lit: what Escape ends is the pin.
	p.want("Escape lets go of the pinned unit", `!document.body.classList.contains("pinned") && !new URLSearchParams(location.search).get("focus") && !document.querySelector("#sg-link.open")`)

	// The other layer is a different tree, not a different coloring of the same one.
	p.click(`.sg-layer button[data-layer="fsl"]`)
	p.do(chromedp.WaitVisible(chromedp.CSS(`.sg-layer button.on[data-layer="fsl"]`)), chromedp.WaitVisible(chromedp.CSS(".n.root")))
	fsl := viewOf(t, p, "fsl")
	want = nil
	for f := range fsl.owner {
		want = append(want, f)
	}
	sort.Strings(want)
	if got := boxes(); list(got) != list(want) {
		t.Errorf("after switching, the tree shows\n  %v\nthe FSL has\n  %v", got, want)
	}
	if probs := p.took(); len(probs) > 0 {
		t.Error(probs)
	}
}
