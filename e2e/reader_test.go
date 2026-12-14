// Package e2e drives the spine reader in a real (headless) Chrome, against the
// real binary. It is its own Go module so the browser driver is not a dependency
// of the sysdef binary, and so `go test ./...` at the repository root stays fast
// and needs no browser. Run it with: cd e2e && go test
package e2e

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sysdef-e2e")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "sysdef")
	build := exec.Command("go", "build", "-o", bin, "./cmd/sysdef")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintln(os.Stderr, string(out))
		os.Exit(1)
	}
	// The page and the binary's sources are outside this module, so Go would not know
	// to run these tests again when they change. Looking at each file tells it.
	for _, d := range []string{"../internal", "../cmd", "../testdata", "../examples"} {
		filepath.WalkDir(d, func(path string, _ os.DirEntry, _ error) error { os.Stat(path); return nil })
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// page is one browser tab on one running reader.
type page struct {
	t    *testing.T
	ctx  context.Context
	url  string
	root string // the sysdef folder being served (a private copy)

	mu       sync.Mutex
	problems []string // console errors, uncaught exceptions, failed requests
}

// open copies a sysdef, optionally adds a links file, starts `sysdef spine` on it and loads the page.
func open(t *testing.T, sysdef, links string) *page {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join("..", filepath.FromSlash(sysdef)))); err != nil {
		t.Fatal(err)
	}
	if links != "" {
		p := filepath.Join(root, ".sysdef", "spine", "links.json")
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(links), 0o644)
	}
	srv := exec.Command(bin, "spine", "--no-open", root)
	out, _ := srv.StdoutPipe()
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Process.Kill(); srv.Wait() })
	url, _ := bufio.NewReader(out).ReadString('\n')

	// The first Chrome start on a fresh machine can take longer than the default 30 seconds.
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.WindowSize(1200, 800), chromedp.StartTimeout(2*time.Minute))
	// GitHub's Linux runners forbid the user namespaces Chrome's sandbox needs,
	// so Chrome refuses to start there. The pages are our own, served locally.
	if os.Getenv("GITHUB_ACTIONS") != "" {
		opts = append(opts, chromedp.NoSandbox)
	}
	actx, cancelA := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelC := chromedp.NewContext(actx)
	t.Cleanup(func() { cancelC(); cancelA() })

	p := &page{t: t, ctx: ctx, url: strings.TrimSpace(url), root: root}
	// Start the browser on the long-lived context (a context with a deadline here would
	// take the browser down with it), before listening, so no request is missed.
	if err := chromedp.Do(ctx); err != nil {
		t.Fatal(err)
	}
	note := func(s string) { p.mu.Lock(); p.problems = append(p.problems, s); p.mu.Unlock() }
	chromedp.Listen(ctx, func(ev any) {
		switch ev := ev.(type) {
		case *runtime.EventExceptionThrown:
			note("exception: " + ev.ExceptionDetails.Text)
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
	p.do(chromedp.Navigate(p.url), chromedp.WaitVisible(chromedp.CSS("main.doc h1")))
	t.Cleanup(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if len(p.problems) > 0 {
			t.Errorf("the page reported problems: %v", p.problems)
		}
	})
	return p
}

// do runs actions, giving each call 30 seconds.
func (p *page) do(actions ...chromedp.Action[chromedp.Void]) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	if err := chromedp.Do(ctx, actions...); err != nil {
		p.t.Fatal(err)
	}
}

// js evaluates an expression in the page and returns its value.
func js[T any](p *page, expr string) T {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	v, err := chromedp.Run(ctx, chromedp.Evaluate[T](expr))
	if err != nil {
		p.t.Fatal(err)
	}
	return v
}

// click is a real mouse click on the first element matching the selector.
func (p *page) click(sel string) {
	p.t.Helper()
	p.do(chromedp.ScrollIntoView(chromedp.CSS(sel)), chromedp.Click(chromedp.CSS(sel)))
}

func (p *page) reload() {
	p.t.Helper()
	p.do(chromedp.Reload(), chromedp.WaitVisible(chromedp.CSS("main.doc h1")))
}

func (p *page) want(what, expr string) {
	p.t.Helper()
	if !js[bool](p, expr) {
		p.t.Errorf("%s: not true: %s", what, expr)
	}
}

const kiosk = "testdata/kiosk"

// Selectors for the Till part of the kiosk.
const (
	till     = `[id="u-Kiosk.Till"]`
	tillReq  = till + ` [data-tog="req"]`
	tillConn = till + ` [data-tog="conn"]`
	tillMech = till + ` .more [data-mech]`
)

const kioskLinks = `{"version":1,"generated_by":"test","items":[
 {"req":"Kiosk.charge_without_ticket",
  "refined_by":[{"fqn":"Kiosk.Till.hold_before_capture","quote":"The card is only held, not charged"}],
  "met_by":[{"fqn":"Kiosk.Till.purchase","step":"2b","quote":"release the hold so the visitor is not charged"},
            {"fqn":"Kiosk.Till.purchase","quote":"this sentence is not in the sysdef"}]}]}`

func TestTheDocumentIsTheHL(t *testing.T) {
	p := open(t, kiosk, "")
	p.want("the system is the title", `document.querySelector("main.doc h1").textContent === "Kiosk"`)
	p.want("its description is shown", `document.querySelector("main.doc .lede").textContent.includes("A ticket kiosk.")`)
	// One heading per HL part, in the order the HL lists them; the external one in its own group.
	got := js[string](p, `[...document.querySelectorAll("main.doc section.unit")].map(s => s.id).join(" ")`)
	if want := "u-Kiosk u-Kiosk.Till u-Kiosk.Printer u-Kiosk.Ledger u-external u-Kiosk.PaperVendor"; got != want {
		t.Errorf("sections:\n got %s\nwant %s", got, want)
	}
	p.want("the contents list has the same parts",
		`[...document.querySelectorAll("nav.toc a")].map(a => a.textContent).join("|") === "The system|Till|Printer|Ledger|External systems"`)
	// Detail starts folded away: the description is there, requirements are not.
	p.want("requirements start hidden", `document.querySelectorAll(".sec-req.open, .sec-conn.open").length === 0`)
	p.want("a reference in prose is a link to the part", `!!document.querySelector('main.doc .lede a.ref')`)
	// Only parts with an FSL offer "how it works". The Ledger is HL only.
	p.want("Till has FSL detail", `!!document.querySelector('`+tillMech+`')`)
	p.want("Ledger has none", `!document.querySelector('[id="u-Kiosk.Ledger"] [data-mech]')`)
	// Nothing was read by an LLM, so nothing on the page says so.
	p.want("no LLM label without links", `!document.querySelector("main.doc").textContent.toLowerCase().includes("read by an llm") && !document.querySelector(".sd-top .lbl.llm")`)
}

func TestAPartsDetailOpensAndClosesAgain(t *testing.T) {
	p := open(t, kiosk, "")
	open := `document.querySelector('` + till + ` .sec-req').classList.contains("open")`
	shown := `document.querySelector('` + till + ` .sec-req').offsetParent !== null`

	p.click(tillReq)
	p.want("first click opens", open+" && "+shown)
	p.want("the requirement text is on the page", `document.querySelector('`+till+` .sec-req').textContent.includes("A payment is refunded when printing fails.")`)
	p.want("other parts stay closed", `document.querySelectorAll(".sec-req.open").length === 1`)
	p.click(tillReq)
	p.want("second click closes", "!("+open+") && !("+shown+")")
	p.click(tillReq)
	p.want("third click opens again", open)

	// Connections are a separate switch on the same part.
	p.click(tillConn)
	p.want("connections open", `document.querySelector('`+till+` .sec-conn').classList.contains("open")`)
	p.click(tillConn)
	p.want("connections close, requirements stay open", `!document.querySelector('`+till+` .sec-conn').classList.contains("open") && `+open)
}

func TestTheSidebarSwitchesSetEveryPart(t *testing.T) {
	p := open(t, kiosk, "")
	box := `document.querySelector('[data-show="req"]')`
	n := js[int](p, `document.querySelectorAll('[data-tog="req"]').length`)
	if n < 2 {
		t.Fatalf("need at least two parts with requirements, have %d", n)
	}
	openCount := func() int { return js[int](p, `document.querySelectorAll(".sec-req.open").length`) }

	p.click(`[data-show="req"]`)
	if got := openCount(); got != n {
		t.Errorf("ticking the box opened %d of %d parts", got, n)
	}
	// Close one part by hand: the box shows a dash, neither ticked nor empty.
	p.click(tillReq)
	p.want("box is a dash when only some are open", box+`.indeterminate && !`+box+`.checked`)
	p.click(tillReq)
	p.want("box is ticked when all are open again", box+`.checked && !`+box+`.indeterminate`)

	p.reload()
	if got := openCount(); got != n {
		t.Errorf("after a reload %d of %d parts are open; the choice was not remembered", got, n)
	}
	p.click(`[data-show="req"]`)
	if got := openCount(); got != 0 {
		t.Errorf("unticking the box left %d parts open", got)
	}
	p.reload()
	if got := openCount(); got != 0 {
		t.Errorf("after a reload %d parts are open; unticking was not remembered", got)
	}
}

// Opening or closing detail must not move what the reader is looking at. This
// uses the larger OpenClaw example in a short window, scrolled into the middle.
func TestThePageDoesNotJumpWhenDetailOpens(t *testing.T) {
	p := open(t, "examples/openclaw", "")
	p.do(chromedp.EmulateViewport(1200, 500))
	top := func(el string) float64 { return js[float64](p, el+`.getBoundingClientRect().top`) }
	stays := func(what, el string, before float64) {
		t.Helper()
		if after := top(el); after < before-2 || after > before+2 {
			t.Errorf("%s: moved from %.0fpx to %.0fpx down the window", what, before, after)
		}
	}

	// A part's own switch: the switch that was clicked stays under the mouse.
	idx := js[int](p, `Math.floor(document.querySelectorAll('[data-tog="req"]').length / 2)`)
	btn := fmt.Sprintf(`document.querySelectorAll('[data-tog="req"]')[%d]`, idx)
	js[bool](p, btn+`.scrollIntoView({block: "center"}), true`)
	before := top(btn)
	js[bool](p, btn+`.click(), true`)
	stays("opening one part's requirements", btn, before)
	js[bool](p, btn+`.click(), true`)
	stays("closing them", btn, before)

	// The sidebar switches change the height of every part above the reader's place.
	// Put a heading from the middle of the document at the top of the window: it must stay there.
	h := fmt.Sprintf(`document.querySelectorAll("main.doc section.unit h3, main.doc section.unit h2")[%d]`,
		js[int](p, `Math.floor(document.querySelectorAll("main.doc section.unit h3, main.doc section.unit h2").length / 2)`))
	js[bool](p, `window.scrollBy(0, `+h+`.getBoundingClientRect().top - 60), true`)
	before = top(h)
	if before < 55 || before > 65 || js[float64](p, `window.scrollY`) < 500 {
		t.Fatalf("setup: heading is at %.0fpx, page scrolled %.0fpx", before, js[float64](p, `window.scrollY`))
	}
	for _, step := range []struct{ what, box string }{
		{"opening every part's requirements", "req"}, {"opening every part's connections", "conn"},
		{"closing every part's requirements", "req"}, {"closing every part's connections", "conn"},
	} {
		p.click(`[data-show="` + step.box + `"]`)
		stays(step.what, h, before)
	}
}

func TestHowItWorksOpensTheFSLInPlace(t *testing.T) {
	p := open(t, kiosk, "")
	box := `document.querySelector('` + till + ` .mech')`
	p.want("starts closed and empty", box+`.hidden && `+box+`.textContent === ""`)
	p.click(tillMech)
	p.want("opens", `!`+box+`.hidden`)
	p.want("shows the FSL description", box+`.textContent.includes("Takes card payments and records each")`)
	p.want("says which file it came from", box+`.querySelector(".file").textContent === "fsl/Kiosk/Till.yaml:1"`)
	for _, name := range []string{"hold_before_capture", "capture_twice", "sale", "hold_timeout", "purchase"} {
		p.want("lists the FSL entry "+name, box+`.textContent.includes("`+name+`")`)
	}
	p.want("the HL text above is still there", `document.querySelector('`+till+` .col > .prose').textContent.includes("Takes payment and asks the")`)
	p.click(till + ` [data-closemech]`)
	p.want("the close button closes it", box+`.hidden`)
	p.click(tillMech)
	p.click(tillMech)
	p.want("the toggle closes it too", box+`.hidden`)
}

func TestLinksAppearUnderTheirRequirement(t *testing.T) {
	p := open(t, kiosk, kioskLinks)
	p.want("the page says an LLM contributed", `!!document.querySelector(".sd-top .lbl.llm")`)
	p.click(`[data-show="req"]`)

	linked := `document.querySelector('[data-req="Kiosk.charge_without_ticket"]')`
	fold := linked + `.nextElementSibling`
	p.want("a requirement with links can be opened", `!!`+linked)
	p.want("one with no links and no FSL entry of the same name cannot", `!document.querySelector('[data-req="Kiosk.ticket_for_every_payment"]')`)

	p.click(`[data-req="Kiosk.charge_without_ticket"]`)
	p.want("the fold opens", `!`+fold+`.hidden`)
	p.want("links are labelled as read by an LLM", fold+`.textContent.includes("read by an LLM")`)
	p.want("the related FSL requirement is shown in full", fold+`.textContent.includes("until the printer reports success")`)
	marks := js[string](p, `[...`+fold+`.querySelectorAll("mark.q")].map(m => m.textContent).join("|")`)
	if want := "The card is only held, not charged|release the hold so the visitor is not charged"; marks != want {
		t.Errorf("highlighted quotes:\n got %s\nwant %s", marks, want)
	}
	p.want("the link whose quote is not in the sysdef is not shown", `!document.body.textContent.includes("this sentence is not in the sysdef")`)
	p.click(`[data-req="Kiosk.charge_without_ticket"]`)
	p.want("the fold closes", fold+`.hidden`)
}

func TestAnEditToTheYAMLShowsOnReload(t *testing.T) {
	p := open(t, kiosk, kioskLinks)
	file := filepath.Join(p.root, "fsl", "Kiosk", "Till.yaml")
	raw, _ := os.ReadFile(file)
	edited := strings.Replace(string(raw), "release the hold", "drop the hold", 1)
	edited = strings.Replace(edited, "Takes card payments", "Accepts card payments", 1)
	os.WriteFile(file, []byte(edited), 0o644)
	p.reload()

	p.click(tillMech)
	p.want("the new text is shown", `document.querySelector('`+till+` .mech').textContent.includes("Accepts card payments")`)
	// The link that quoted the old wording is gone; the other one is still there.
	p.click(`[data-show="req"]`)
	p.click(`[data-req="Kiosk.charge_without_ticket"]`)
	marks := js[string](p, `[...document.querySelectorAll(".reqfold mark.q")].map(m => m.textContent).join("|")`)
	if marks != "The card is only held, not charged" {
		t.Errorf("highlighted quotes after the edit: %q", marks)
	}
}

// The examples in the repository must render without errors too.
func TestTheExamplesRender(t *testing.T) {
	for _, ex := range []string{"examples/openclaw", "examples/fileserver"} {
		t.Run(ex, func(t *testing.T) {
			p := open(t, ex, "")
			p.click(`[data-show="req"]`)
			p.click(`[data-show="conn"]`)
			// Open every "how it works" panel and every requirement fold.
			n := js[int](p, `(() => { const b = [...document.querySelectorAll("main.doc .more [data-mech], [data-req]")]; b.forEach(x => x.click()); return b.length })()`)
			if n == 0 {
				t.Error("nothing to open")
			}
			p.want("every panel has content", `[...document.querySelectorAll("main.doc .mech")].filter(m => !m.hidden).every(m => m.textContent.length > 20)`)
		})
	}
}
