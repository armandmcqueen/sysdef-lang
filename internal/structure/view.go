// Package structure answers the questions an agent asks to find its way around
// a sysdef: what are the parts, what does this one do, what does it connect to
// and why. Answers are plain text, short enough to read whole, and every name in
// them can be handed back to the next command.
//
// Everything is shown for one layer at a time, or for both side by side. The HL
// (the intent) and the FSL (the implementation) are never blended into one answer.
package structure

import (
	"sort"
	"strings"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

// View is one layer of a sysdef seen as a graph. Its nodes are units and actors;
// everything else (requirements, behaviors, data, settings) belongs to the nearest
// node above it.
type View struct {
	M     *model.Model
	Layer string
	Root  string
	// Nodes in tree order: a node comes before its parts.
	Nodes []string

	in      map[string]bool   // every entity in view
	parent  map[string]string // node -> owning node; "" for the root
	kids    map[string][]string
	links   []*Link
	linkIdx map[[2]string]*Link
}

// Link is every reference from one node to another, in that direction.
type Link struct {
	From, To            string
	Declared, Mentioned int
	Refs                []model.Ref
}

func (l *Link) N() int { return l.Declared + l.Mentioned }

// Look builds the view of one layer. Like the maps, it holds what the layer
// defines plus anything its references name that it does not define (the FSL
// naming an external system only the HL describes), so a connection always has
// somewhere to end. See Borrowed.
func Look(m *model.Model, layer string) *View {
	v := &View{M: m, Layer: layer, Root: m.Meta.System, in: map[string]bool{}, parent: map[string]string{}, kids: map[string][]string{}, linkIdx: map[[2]string]*Link{}}
	keep := func(f string) {
		for e := m.Entities[f]; e != nil; e = m.Entities[f] {
			v.in[f] = true
			if e.Owner == nil {
				return
			}
			f = *e.Owner
		}
	}
	for f, e := range m.Entities {
		if e.Layers[layer] != nil {
			v.in[f] = true
		}
	}
	keep(v.Root)
	for _, r := range m.Refs {
		if r.Layer == layer {
			keep(r.Target)
		}
	}
	for _, f := range m.Order {
		if v.IsNode(f) && f != v.Root {
			o := v.NodeOf(*m.Entities[f].Owner)
			v.parent[f] = o
		}
	}
	// Parts in the order the layer lists them, then anything it does not list.
	seen := map[string]bool{}
	add := func(o, c string) {
		if v.IsNode(c) && v.parent[c] == o && !seen[c] {
			seen[c] = true
			v.kids[o] = append(v.kids[o], c)
		}
	}
	for _, f := range m.Order {
		if r := v.Rec(f); r != nil && v.IsNode(f) {
			for _, c := range append(append([]string{}, r.Components...), r.Actors...) {
				add(f, c)
			}
		}
	}
	for _, f := range m.Order {
		if o, ok := v.parent[f]; ok {
			add(o, f)
		}
	}
	var walk func(string)
	walk = func(f string) {
		v.Nodes = append(v.Nodes, f)
		for _, c := range v.kids[f] {
			walk(c)
		}
	}
	if v.Root != "" {
		walk(v.Root)
	}
	for _, r := range m.Refs {
		if r.Layer != layer {
			continue
		}
		a, b := v.NodeOf(r.Src), v.NodeOf(r.Target)
		if a == "" || b == "" || a == b {
			continue
		}
		l := v.linkIdx[[2]string{a, b}]
		if l == nil {
			l = &Link{From: a, To: b}
			v.linkIdx[[2]string{a, b}] = l
			v.links = append(v.links, l)
		}
		l.add(r)
	}
	return v
}

func (l *Link) add(r model.Ref) {
	if r.Via == "connects_to" {
		l.Declared++
	} else {
		l.Mentioned++
	}
	l.Refs = append(l.Refs, r)
}

// Rec is what the layer says about an entity. For a borrowed entity it is what the
// other layer says, so that its kind and name are still known.
func (v *View) Rec(f string) *model.Rec {
	e := v.M.Entities[f]
	if e == nil {
		return nil
	}
	if r := e.Layers[v.Layer]; r != nil {
		return r
	}
	for _, l := range model.Layers {
		if r := e.Layers[l]; r != nil {
			return r
		}
	}
	return nil
}

// Borrowed reports whether the layer names the entity without defining it.
func (v *View) Borrowed(f string) bool {
	e := v.M.Entities[f]
	return e != nil && v.in[f] && e.Layers[v.Layer] == nil
}

func (v *View) Has(f string) bool { return v.in[f] }

func (v *View) Kind(f string) string {
	if r := v.Rec(f); r != nil {
		return r.Kind
	}
	return ""
}

func (v *View) IsNode(f string) bool {
	k := v.Kind(f)
	return v.in[f] && (k == "unit" || k == "actor")
}

// External reports whether the sysdef marks the unit as existing but not built by it.
func (v *View) External(f string) bool {
	e := v.M.Entities[f]
	if e == nil {
		return false
	}
	for _, r := range e.Layers {
		if r.External != nil && *r.External {
			return true
		}
	}
	return false
}

// NodeOf is the nearest unit or actor at or above an entity.
func (v *View) NodeOf(f string) string {
	for f != "" && !v.IsNode(f) {
		e := v.M.Entities[f]
		if e == nil || e.Owner == nil {
			return ""
		}
		f = *e.Owner
	}
	return f
}

func (v *View) Parts(f string) []string { return v.kids[f] }
func (v *View) Parent(f string) string  { return v.parent[f] }

// Path is the chain of owners from the root down to f, both included.
func (v *View) Path(f string) []string {
	var out []string
	for ; f != ""; f = v.parent[f] {
		out = append([]string{f}, out...)
	}
	return out
}

// Within reports whether f is anc or sits somewhere inside it.
func (v *View) Within(f, anc string) bool {
	for ; f != ""; f = v.parent[f] {
		if f == anc {
			return true
		}
	}
	return false
}

// Around is the connections crossing a node's boundary, counting everything inside
// it: what it uses and what uses it, each grouped by the unit at the other end and
// ordered strongest first.
func (v *View) Around(f string) (uses, usedBy []*Link) {
	out, in := map[string]*Link{}, map[string]*Link{}
	for _, l := range v.links {
		a, b := v.Within(l.From, f), v.Within(l.To, f)
		if a == b {
			continue
		}
		m, other, from, to := out, l.To, f, l.To
		if b {
			m, other, from, to = in, l.From, l.From, f
		}
		g := m[other]
		if g == nil {
			g = &Link{From: from, To: to}
			m[other] = g
		}
		for _, r := range l.Refs {
			g.add(r)
		}
	}
	return v.strongest(out), v.strongest(in)
}

// Among is the connections between the parts of a node, plus those between a part
// and the rest of the system. The outside end is shown no deeper than needed: as
// the unit that sits beside the node, or beside one of its owners.
func (v *View) Among(f string) []*Link {
	rep := func(n string) string {
		p := v.Path(n)
		for i, x := range p {
			if x == f {
				if i+1 < len(p) {
					return p[i+1]
				}
				return f // something the node states itself, not one of its parts
			}
		}
		// outside: the first step away from the owners the two have in common
		own := map[string]bool{}
		for _, x := range v.Path(f) {
			own[x] = true
		}
		for _, x := range p {
			if !own[x] {
				return x
			}
		}
		return n
	}
	m := map[string]*Link{}
	for _, l := range v.links {
		a, b := rep(l.From), rep(l.To)
		if a == b || !(v.Within(l.From, f) || v.Within(l.To, f)) {
			continue
		}
		k := a + "\x00" + b
		g := m[k]
		if g == nil {
			g = &Link{From: a, To: b}
			m[k] = g
		}
		for _, r := range l.Refs {
			g.add(r)
		}
	}
	return v.strongest(m)
}

// Between is every reference from anything inside a to anything inside b.
func (v *View) Between(a, b string) []model.Ref {
	var out []model.Ref
	for _, l := range v.links {
		if v.Within(l.From, a) && v.Within(l.To, b) {
			out = append(out, l.Refs...)
		}
	}
	return out
}

func (v *View) strongest(m map[string]*Link) []*Link {
	pos := map[string]int{}
	for i, n := range v.Nodes {
		pos[n] = i
	}
	out := make([]*Link, 0, len(m))
	for _, l := range m {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.N() != b.N() {
			return a.N() > b.N()
		}
		if a.Declared != b.Declared {
			return a.Declared > b.Declared
		}
		if a.From != b.From {
			return pos[a.From] < pos[b.From]
		}
		return pos[a.To] < pos[b.To]
	})
	return out
}

// Summary is the first sentence of what the layer says an entity is.
func (v *View) Summary(f string) string {
	r := v.Rec(f)
	if r == nil {
		return ""
	}
	text := r.Text
	switch {
	case r.Description != nil:
		text = *r.Description
	case r.Entry != nil && r.Entry.Description != nil:
		text = *r.Entry.Description
	case r.Intro != nil && strings.TrimSpace(*r.Intro) != "":
		text = *r.Intro
	case len(r.Steps) > 0: // a behavior that starts straight at step 1
		text = r.Steps[0].Text
	}
	s := model.Sentences(text)
	if len(s) == 0 {
		return ""
	}
	return s[0]
}
