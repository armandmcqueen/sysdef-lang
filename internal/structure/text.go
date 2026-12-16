package structure

import (
	_ "embed"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

// Skill is the instructions for an agent reading a sysdef with these commands.
//
//go:embed skill.md
var Skill string

var layerName = map[string]string{"hl": "HL, the intent", "fsl": "FSL, the implementation"}

// Resolve turns what a caller typed into a full name: a full name as it is, or the
// tail of exactly one ("Access", "Gateway.Access"), ignoring case.
func Resolve(m *model.Model, name string) (string, error) {
	if m.Entities[name] != nil {
		return name, nil
	}
	typed := "." + strings.Trim(name, "[]. ")
	want := strings.ToLower(typed)
	var hits []string
	for _, f := range m.Order {
		if strings.HasSuffix("."+strings.ToLower(f), want) {
			hits = append(hits, f)
		}
	}
	// Several end that way: one spelled exactly so wins, then the only unit among them.
	for _, better := range []func(string) bool{
		func(f string) bool { return strings.HasSuffix("."+f, typed) },
		func(f string) bool { return m.Entities[f].Kind == "unit" },
	} {
		var keep []string
		for _, f := range hits {
			if better(f) {
				keep = append(keep, f)
			}
		}
		if len(keep) > 0 {
			hits = keep
		}
	}
	switch {
	case len(hits) == 1:
		return hits[0], nil
	case len(hits) > 1:
		if len(hits) > 15 {
			hits = append(hits[:15], "...")
		}
		return "", fmt.Errorf("%q could be any of these; use more of the name:\n  %s", name, strings.Join(hits, "\n  "))
	}
	// Nothing ends that way: offer names that contain it.
	for _, f := range m.Order {
		if strings.Contains(strings.ToLower(f), want[1:]) && len(hits) < 15 {
			hits = append(hits, f)
		}
	}
	if len(hits) > 0 {
		return "", fmt.Errorf("nothing is named %q. Names containing it:\n  %s", name, strings.Join(hits, "\n  "))
	}
	return "", fmt.Errorf("nothing is named %q. `sysdef agent tree` lists the units, `sysdef agent find` searches names and text", name)
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	if strings.HasSuffix(one, "y") {
		return fmt.Sprintf("%d %sies", n, one[:len(one)-1])
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// short cuts a sentence at a word so a line of the tree stays one line.
func short(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := strings.LastIndexByte(s[:max], ' ')
	if cut < max/2 {
		cut = max
	}
	return s[:cut] + " ..."
}

func (v *View) tag(f string) string {
	switch {
	case v.Kind(f) == "actor":
		return " (actor)"
	case v.External(f):
		return " (external)"
	}
	return ""
}

// Tree prints the ownership tree under a node, one line per unit. Depth 0 means all
// of it.
func (v *View) Tree(w io.Writer, under string, depth int) {
	units, actors := 0, 0
	for _, n := range v.Nodes {
		if v.Kind(n) == "actor" {
			actors++
		} else {
			units++
		}
	}
	fmt.Fprintf(w, "%s (%s): %s", v.Root, layerName[v.Layer], plural(units, "unit"))
	if actors > 0 {
		fmt.Fprintf(w, ", %s", plural(actors, "actor"))
	}
	fmt.Fprintf(w, ", %s between them\n", plural(len(v.links), "connection"))
	fmt.Fprintln(w, "-> N: how many other units it refers to. <- N: how many refer to it. Both include everything inside the unit, and count each unit at the other end separately, at any level.")
	fmt.Fprintln(w)
	var walk func(f string, level int)
	walk = func(f string, level int) {
		uses, usedBy := v.Around(f)
		parts := v.Parts(f)
		var facts []string
		if len(parts) > 0 {
			s := plural(len(parts), "part")
			if depth > 0 && level >= depth {
				s += ", not shown"
			}
			facts = append(facts, s)
		}
		if len(uses) > 0 {
			facts = append(facts, fmt.Sprintf("-> %d", len(uses)))
		}
		if len(usedBy) > 0 {
			facts = append(facts, fmt.Sprintf("<- %d", len(usedBy)))
		}
		name := strings.TrimPrefix(f, v.Parent(f)+".")
		if level == 0 {
			name = f
		}
		line := strings.Repeat("  ", level) + name + v.tag(f)
		if len(facts) > 0 {
			line += " [" + strings.Join(facts, ", ") + "]"
		}
		if v.Borrowed(f) && f != v.Root {
			line += ": named here, defined only in the other layer"
		} else if s := v.Summary(f); s != "" {
			line += ": " + short(s, 140)
		}
		fmt.Fprintln(w, line)
		if depth > 0 && level >= depth {
			return
		}
		for _, c := range parts {
			walk(c, level+1)
		}
	}
	walk(under, 0)
}

var entryTitles = []struct{ field, title string }{
	{"must", "must"}, {"must_not", "must not"}, {"behavior", "behaviors"}, {"data", "data"}, {"config", "settings"},
}

// Show prints everything the sysdef says about one entity, one layer after the
// other: for a unit, its text, parts, entries and connections; for anything else,
// its text and what refers to it.
func Show(w io.Writer, m *model.Model, name string, layers []string) {
	e := m.Entities[name]
	fmt.Fprintf(w, "%s  (%s)\n", name, strings.ReplaceAll(e.Kind, "_", " "))
	for _, l := range layers {
		v := Look(m, l)
		fmt.Fprintf(w, "\n== %s ==\n", layerName[l])
		r := e.Layers[l]
		if r == nil && !v.Has(name) {
			fmt.Fprintln(w, "Not in this layer.")
			continue
		}
		if r == nil {
			if name == v.Root {
				fmt.Fprintln(w, "This layer has no file for the system itself; its parts are below.")
			} else {
				fmt.Fprintln(w, "This layer refers to it but does not describe it. The other layer does.")
			}
		} else {
			fmt.Fprintf(w, "source: %s:%d\n", r.File, r.Line)
		}
		if v.IsNode(name) {
			v.showNode(w, name, r)
		} else {
			v.showEntry(w, name, r)
		}
	}
}

func (v *View) showNode(w io.Writer, f string, r *model.Rec) {
	if o := v.Parent(f); o != "" {
		fmt.Fprintf(w, "part of: %s\n", o)
	}
	if v.External(f) {
		fmt.Fprintln(w, "external: it exists, but is not built by this system")
	}
	if r != nil && r.Description != nil {
		fmt.Fprintf(w, "\n%s\n", strings.TrimSpace(*r.Description))
	}
	if parts := v.Parts(f); len(parts) > 0 {
		fmt.Fprintf(w, "\nparts (%d):\n", len(parts))
		for _, c := range parts {
			fmt.Fprintf(w, "  %s%s: %s\n", strings.TrimPrefix(c, f+"."), v.tag(c), short(v.Summary(c), 160))
		}
	}
	if r != nil {
		for _, t := range entryTitles {
			names := *r.List(t.field)
			if len(names) == 0 {
				continue
			}
			fmt.Fprintf(w, "\n%s (%d):\n", t.title, len(names))
			for _, n := range names {
				text := short(v.Summary(n), 200)
				if t.field == "must" || t.field == "must_not" {
					text = oneLine(v.Rec(n).Text) // a requirement is its exact words
				}
				fmt.Fprintf(w, "  %s: %s\n", v.M.Entities[n].Name, text)
			}
		}
	}
	uses, usedBy := v.Around(f)
	v.showLinks(w, "refers to", "no other unit, as far as this layer states", f, uses, true)
	v.showLinks(w, "referred to by", "no other unit, as far as this layer states (not proof that nothing depends on it)", f, usedBy, false)
	for _, l := range append(uses, usedBy...) {
		if l.N() > 1 {
			fmt.Fprintln(w, "\n(+N more): `sysdef agent links <folder> <this> <other>` prints every sentence between two units.")
			break
		}
	}
}

func (v *View) showLinks(w io.Writer, title, none, f string, links []*Link, out bool) {
	if len(links) == 0 {
		fmt.Fprintf(w, "\n%s: %s\n", title, none)
		return
	}
	fmt.Fprintf(w, "\n%s (%d):\n", title, len(links))
	for _, l := range links {
		other := l.To
		if !out {
			other = l.From
		}
		best := l.Refs[0]
		for _, r := range l.Refs {
			if r.Via == "connects_to" {
				best = r
				break
			}
		}
		// Which part of f is really at this end, when it is not f itself.
		mine := v.NodeOf(best.Src)
		if !out {
			mine = v.NodeOf(best.Target)
		}
		through := ""
		if mine != f {
			through = ", through " + strings.TrimPrefix(mine, f+".")
		}
		more := ""
		if l.N() > 1 {
			more = fmt.Sprintf(" (+%d more)", l.N()-1)
		}
		fmt.Fprintf(w, "  %s%s [%s%s]: %s%s\n", other, v.tag(other), strength(l), through, short(best.Sentence, 220), more)
	}
}

func strength(l *Link) string {
	if l.Declared == 0 {
		return "mentioned"
	}
	return "declared"
}

func (v *View) showEntry(w io.Writer, f string, r *model.Rec) {
	fmt.Fprintf(w, "belongs to: %s\n", v.NodeOf(f))
	if r != nil {
		fmt.Fprintln(w)
		switch {
		case r.Entry != nil:
			printEntry(w, r.Entry, "")
		case len(r.Steps) > 0:
			if r.Intro != nil && strings.TrimSpace(*r.Intro) != "" {
				fmt.Fprintln(w, strings.TrimSpace(*r.Intro))
			}
			for _, s := range r.Steps {
				fmt.Fprintf(w, "%s. %s\n", s.N, s.Text)
				for _, x := range s.Sub {
					fmt.Fprintf(w, "   %s. %s\n", x.N, x.Text)
				}
			}
		default:
			fmt.Fprintln(w, strings.TrimSpace(r.Text))
		}
	}
	var refs []model.Ref
	for _, x := range v.M.Refs {
		if x.Layer == v.Layer && x.Target == f {
			refs = append(refs, x)
		}
	}
	if len(refs) == 0 {
		fmt.Fprintln(w, "\nreferred to by: nothing in this layer")
		return
	}
	fmt.Fprintf(w, "\nreferred to by (%d):\n", len(refs))
	for _, x := range refs {
		at := x.Src
		if x.Step != "" {
			at += " step " + x.Step
		}
		fmt.Fprintf(w, "  %s: %s\n", at, short(x.Sentence, 220))
	}
}

func printEntry(w io.Writer, e *model.Entry, indent string) {
	if e.Description != nil {
		fmt.Fprintf(w, "%s%s\n", indent, strings.TrimSpace(*e.Description))
	}
	if e.Type != nil {
		fmt.Fprintf(w, "%stype: %s\n", indent, strings.TrimSpace(*e.Type))
	}
	if e.Default != nil {
		fmt.Fprintf(w, "%sdefault: %s\n", indent, strings.TrimSpace(*e.Default))
	}
	for _, f := range e.Fields {
		fmt.Fprintf(w, "%sfield %s:\n", indent, f.Name)
		printEntry(w, f.Entry, indent+"  ")
	}
}

// Links prints the connections among the parts of a node, and between its parts
// and the rest of the system, strongest first.
func (v *View) Links(w io.Writer, under string, min int) {
	all := v.Among(under)
	var links []*Link
	refs, pairs, shown := 0, 0, 0
	for _, l := range all {
		refs += l.N()
		o := find(all, l.To, l.From)
		first := o == nil || indexOf(all, l) < indexOf(all, o)
		if first {
			pairs++
		}
		if l.N() >= min {
			links = append(links, l)
			if first {
				shown++
			}
		}
	}
	rel := func(f string) string {
		if f == under {
			return "(" + v.M.Entities[f].Name + " itself)"
		}
		if v.Within(f, under) {
			return strings.TrimPrefix(f, under+".")
		}
		return f
	}
	fmt.Fprintf(w, "Connections of the parts of %s (%s): %s, %s", under, layerName[v.Layer], plural(pairs, "connected pair"), plural(refs, "reference"))
	if shown < pairs {
		fmt.Fprintf(w, "; showing the %d with %d or more in one direction", shown, min)
	}
	fmt.Fprintln(w, "\nA -> B: A refers to B. Declared: a connects_to entry. Mentioned: a [Name] in prose.\nA <-> B: both. The counts are for A -> B, then for B -> A.")
	if under != v.Root {
		fmt.Fprintf(w, "Short names are parts of %s; full names are outside it.\n", under)
	}
	fmt.Fprintln(w)
	if len(all) == 0 {
		fmt.Fprintln(w, "This layer states no connections here.")
		return
	}
	// Strongest first, so a two-way pair is printed once, in its stronger direction.
	done := map[[2]string]bool{}
	for _, l := range links {
		if done[[2]string{l.To, l.From}] {
			continue
		}
		done[[2]string{l.From, l.To}] = true
		arrow, tail := "->", ""
		if o := find(all, l.To, l.From); o != nil {
			arrow, tail = "<->", "; back: "+counts(o)
		}
		fmt.Fprintf(w, "%s %s %s  %s%s\n", rel(l.From), arrow, rel(l.To), counts(l), tail)
	}
}

func counts(l *Link) string {
	var xs []string
	if l.Declared > 0 {
		xs = append(xs, fmt.Sprintf("%d declared", l.Declared))
	}
	if l.Mentioned > 0 {
		xs = append(xs, fmt.Sprintf("%d mentioned", l.Mentioned))
	}
	return strings.Join(xs, ", ")
}

func indexOf(links []*Link, l *Link) int {
	for i, x := range links {
		if x == l {
			return i
		}
	}
	return -1
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func find(links []*Link, from, to string) *Link {
	for _, l := range links {
		if l.From == from && l.To == to {
			return l
		}
	}
	return nil
}

// Between prints every sentence that connects two units, in each direction.
func (v *View) BetweenText(w io.Writer, a, b string) {
	fmt.Fprintf(w, "Between %s and %s (%s), counting everything inside each.\n", a, b, layerName[v.Layer])
	for _, d := range [][2]string{{a, b}, {b, a}} {
		refs := v.Between(d[0], d[1])
		if len(refs) == 0 {
			fmt.Fprintf(w, "\n%s -> %s: nothing stated\n", d[0], d[1])
			continue
		}
		sort.SliceStable(refs, func(i, j int) bool { return refs[i].Via == "connects_to" && refs[j].Via != "connects_to" })
		fmt.Fprintf(w, "\n%s -> %s (%d):\n", d[0], d[1], len(refs))
		for _, r := range refs {
			how := "mentioned in"
			if r.Via == "connects_to" {
				how = "declared by"
			}
			at := r.Src
			if r.Step != "" {
				at += " step " + r.Step
			}
			fmt.Fprintf(w, "  %s %s, to %s: %s\n", how, at, r.Target, r.Sentence)
		}
	}
}

// Rules prints every requirement under a node, in full, grouped by the unit it is on.
func (v *View) Rules(w io.Writer, under string, onlyMustNot bool) {
	fmt.Fprintf(w, "== %s ==\n", layerName[v.Layer])
	n := 0
	for _, f := range v.Nodes {
		r := v.M.Entities[f].Layers[v.Layer]
		if r == nil || !v.Within(f, under) {
			continue
		}
		var lines []string
		if !onlyMustNot {
			for _, x := range r.Must {
				lines = append(lines, "  must "+v.M.Entities[x].Name+": "+oneLine(v.Rec(x).Text))
			}
		}
		for _, x := range r.MustNot {
			lines = append(lines, "  must not "+v.M.Entities[x].Name+": "+oneLine(v.Rec(x).Text))
		}
		if len(lines) > 0 {
			fmt.Fprintf(w, "\n%s\n%s\n", f, strings.Join(lines, "\n"))
			n += len(lines)
		}
	}
	fmt.Fprintf(w, "\n%s. A requirement on a unit applies to everything inside it.\n", plural(n, "requirement"))
}

// Find prints every named thing whose name or text holds the words, with the
// sentence they are in. Names come first.
func Find(w io.Writer, m *model.Model, text string, layers []string) int {
	q := strings.ToLower(oneLine(text))
	total := 0
	for _, l := range layers {
		var named, said []string
		for _, f := range m.Order {
			r := m.Entities[f].Layers[l]
			if r == nil {
				continue
			}
			kind := strings.ReplaceAll(r.Kind, "_", " ")
			if strings.Contains(strings.ToLower(m.Entities[f].Name), q) {
				v := View{M: m, Layer: l}
				named = append(named, fmt.Sprintf("  %s (%s): %s", f, kind, short(v.Summary(f), 160)))
				continue
			}
			var hits []string
			for _, s := range model.Sentences(r.Text) {
				if strings.Contains(strings.ToLower(s), q) {
					hits = append(hits, s)
				}
			}
			if len(hits) > 0 {
				more := ""
				if len(hits) > 1 {
					more = fmt.Sprintf(" (+%d more)", len(hits)-1)
				}
				said = append(said, fmt.Sprintf("  %s (%s): %s%s", f, kind, short(hits[0], 240), more))
			}
		}
		fmt.Fprintf(w, "== %s ==\n", layerName[l])
		if len(named)+len(said) == 0 {
			fmt.Fprint(w, "Nothing.\n\n")
			continue
		}
		if len(named) > 0 {
			fmt.Fprintf(w, "named (%d):\n%s\n", len(named), strings.Join(named, "\n"))
		}
		if len(said) > 0 {
			fmt.Fprintf(w, "in the text (%d):\n%s\n", len(said), strings.Join(said, "\n"))
		}
		fmt.Fprintln(w)
		total += len(named) + len(said)
	}
	return total
}
