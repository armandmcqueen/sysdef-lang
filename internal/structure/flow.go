package structure

import (
	"fmt"
	"io"
	"strings"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

// Flow prints a behavior and, under each step that names another behavior, that
// behavior too, down to depth. Where a step names a unit but none of its
// behaviors, the sysdef does not say what happens there, and the line says so.
func (v *View) Flow(w io.Writer, name string, depth int) {
	fmt.Fprintf(w, "== %s ==\n", layerName[v.Layer])
	var from []string
	seen := map[string]bool{}
	for _, r := range v.M.Refs {
		if r.Layer == v.Layer && r.Target == name && r.Src != name && v.Kind(r.Src) == "behavior" {
			at := r.Src
			if r.Step != "" {
				at += " step " + r.Step
			}
			if !seen[at] {
				seen[at] = true
				from = append(from, at)
			}
		}
	}
	if len(from) > 0 {
		fmt.Fprintf(w, "named by: %s\n", strings.Join(from, ", "))
	} else {
		fmt.Fprintln(w, "named by: no other behavior")
	}
	fmt.Fprintln(w)

	shown := map[string]bool{}
	follows, stops := 0, 0
	var walk func(f, indent string, level int)
	walk = func(f, indent string, level int) {
		shown[f] = true
		r := v.Rec(f)
		fmt.Fprintf(w, "%s%s\n", indent, f)
		// next prints what the references made at one step lead to.
		next := func(step, in string) {
			done := map[string]bool{}
			for _, ref := range v.M.Refs {
				t := ref.Target
				if ref.Src != f || ref.Layer != v.Layer || ref.Step != step || done[t] || t == f {
					continue
				}
				done[t] = true
				switch {
				case v.Kind(t) == "behavior" && shown[t]:
					follows++
					fmt.Fprintf(w, "%s=> %s (shown above)\n", in, t)
				case v.Kind(t) == "behavior" && level >= depth:
					follows++
					fmt.Fprintf(w, "%s=> %s (not opened: --depth)\n", in, t)
				case v.Kind(t) == "behavior":
					follows++
					walk(t, in+"=> ", level+1)
				case v.Kind(t) == "unit" && t != v.NodeOf(f) && !v.External(t):
					stops++
					fmt.Fprintf(w, "%s=| %s: names the unit, not which behavior%s\n", in, t, v.behaviorsOf(t))
				}
			}
		}
		// Under an arrow, the body lines up with the name after it.
		body := strings.Repeat(" ", len(indent)) + "  "
		if r.Intro != nil && strings.TrimSpace(*r.Intro) != "" {
			fmt.Fprintf(w, "%s%s\n", body, oneLine(*r.Intro))
		} else if len(r.Steps) == 0 {
			fmt.Fprintf(w, "%s%s\n", body, oneLine(r.Text))
		}
		next("", body)
		for _, s := range r.Steps {
			fmt.Fprintf(w, "%s%s. %s\n", body, s.N, oneLine(s.Text))
			next(s.N, body+"   ")
			for _, x := range s.Sub {
				fmt.Fprintf(w, "%s   %s. %s\n", body, x.N, oneLine(x.Text))
				next(s.N+x.N, body+"      ")
			}
		}
	}
	walk(name, "", 1)
	if follows+stops == 0 {
		fmt.Fprintf(w, "\nIts text names no other behavior or unit, so the sysdef does not say what it leads to. `sysdef agent show <folder> %s` lists what its unit connects to.\n", v.NodeOf(name))
		return
	}
	fmt.Fprintf(w, "\n=> leads to another behavior (%d). =| stops at a unit, because the text does not name a behavior (%d).\n", follows, stops)
}

// behaviorsOf offers the places a stopped flow might continue.
func (v *View) behaviorsOf(f string) string {
	r := v.M.Entities[f].Layers[v.Layer]
	if r == nil || len(r.Behavior) == 0 {
		return ""
	}
	var xs []string
	for _, b := range r.Behavior {
		xs = append(xs, v.M.Entities[b].Name)
	}
	return ". It has: " + strings.Join(xs, ", ")
}

// BehaviorIn resolves a name to a behavior, and says what to pick when it is not one.
func BehaviorIn(m *model.Model, name string) (string, error) {
	f, err := Resolve(m, name)
	if err != nil {
		return "", err
	}
	e := m.Entities[f]
	if e.Kind == "behavior" {
		return f, nil
	}
	var has []string
	for _, x := range m.Order {
		if o := m.Entities[x]; o.Kind == "behavior" && strings.HasPrefix(x, f+".") {
			has = append(has, x)
		}
	}
	kind := strings.ReplaceAll(e.Kind, "_", " ")
	if len(has) == 0 {
		return "", fmt.Errorf("%s is a %s with no behaviors in it. `sysdef agent find` searches for one", f, kind)
	}
	return "", fmt.Errorf("%s is a %s. flow needs one of its behaviors:\n  %s", f, kind, strings.Join(has, "\n  "))
}
