package model

import (
	"sort"
	"strings"
	"testing"
)

// A sysdef that is one valid unit plus whatever a case adds.
const sys = "system: Sys\ndescription: A system.\n"

// One case per rule of the checker. Each is the smallest sysdef that breaks the
// rule, and lists every problem that must be reported for it: no more, no fewer,
// so a rule that starts firing where it should not also fails here.
func TestCheckerRules(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"a valid unit has no problems", map[string]string{"hl/Sys.yaml": sys}, nil},
		{"file is not a mapping", map[string]string{"hl/Sys.yaml": "- a\n- b\n"},
			[]string{"hl/Sys.yaml: not a unit (expected a mapping)"}},
		{"unit has no name", map[string]string{"hl/Sys.yaml": "description: Nameless.\n"},
			[]string{"hl/Sys.yaml: no system or component name"}},
		{"name does not match the file path", map[string]string{
			"hl/Sys.yaml":      sys + "components:\n  Part:\n",
			"hl/Sys/Part.yaml": "component: Sys.Other\ndescription: A part.\n",
		}, []string{
			"hl/Sys/Part.yaml: name Sys.Other does not match path",
			"Sys.Part: listed under components but has no file in either layer",
		}},
		{"unknown unit field", map[string]string{"hl/Sys.yaml": sys + "colour: red\n"},
			[]string{"hl/Sys.yaml: unknown field colour"}},
		{"unit defined inline and in its own file", map[string]string{
			"hl/Sys.yaml":      sys + "components:\n  Part:\n    description: Inline.\n",
			"hl/Sys/Part.yaml": "component: Sys.Part\ndescription: Own file.\n",
		}, []string{"Sys.Part is defined twice in the HL"}},
		{"the same unit in both layers is not a duplicate", map[string]string{
			"hl/Sys.yaml": sys, "fsl/Sys.yaml": sys,
		}, nil},
		{"two entries of one unit share a name", map[string]string{
			"hl/Sys.yaml": sys + "must:\n  thing: Be good.\ndata:\n  thing: A thing.\n",
		}, []string{"hl/Sys.yaml: name thing used twice in Sys"}},
		{"an entry shares a name with a component", map[string]string{
			"hl/Sys.yaml": sys + "components:\n  Part:\n    description: A part.\nactors:\n  Part: A person.\n",
		}, []string{"hl/Sys.yaml: name Part used twice in Sys", "hl/Sys.yaml: Sys.Part is defined twice in the HL"}},
		{"the same entry name in two units is fine", map[string]string{
			"hl/Sys.yaml": sys + "data:\n  thing: A thing.\ncomponents:\n  Part:\n    description: A part.\n    data:\n      thing: Another.\n",
		}, nil},
		{"actor with an unknown key", map[string]string{
			"hl/Sys.yaml": sys + "actors:\n  User:\n    description: A person.\n    role: admin\n",
		}, []string{"hl/Sys.yaml: actor User: unknown key role"}},
		{"behavior that is not prose", map[string]string{
			"hl/Sys.yaml": sys + "behavior:\n  run:\n    steps: many\n",
		}, []string{"hl/Sys.yaml: Sys.run must be prose"}},
		{"requirement that is not prose", map[string]string{
			"hl/Sys.yaml": sys + "must:\n  safe:\n    - one\n    - two\nmust_not:\n  leak:\n    why: because\n",
		}, []string{"hl/Sys.yaml: Sys.safe must be prose", "hl/Sys.yaml: Sys.leak must be prose"}},
		{"component with no file", map[string]string{"hl/Sys.yaml": sys + "components:\n  Part:\n"}, []string{
			"hl/Sys.yaml: no file for Sys.Part",
			"Sys.Part: listed under components but has no file in either layer",
		}},
		{"component with a file in only one layer", map[string]string{
			"hl/Sys.yaml":       sys + "components:\n  Part:\n",
			"fsl/Sys.yaml":      sys + "components:\n  Part:\n",
			"fsl/Sys/Part.yaml": "component: Sys.Part\ndescription: A part.\n",
		}, []string{"hl/Sys.yaml: no file for Sys.Part"}},
		{"component that is neither empty nor a unit", map[string]string{
			"hl/Sys.yaml": sys + "components:\n  Part: just some words\n",
		}, []string{"hl/Sys.yaml: component Sys.Part must be empty (own file) or a unit"}},
		{"data entry with an unknown key", map[string]string{
			"hl/Sys.yaml": sys + "data:\n  thing:\n    description: A thing.\n    shape: round\n",
		}, []string{"hl/Sys.yaml: Sys.thing: unknown entry key shape"}},
		{"nested data field with an unknown key", map[string]string{
			"hl/Sys.yaml": sys + "config:\n  limit:\n    fields:\n      max:\n        type: integer\n        unit: bytes\n",
		}, []string{"hl/Sys.yaml: Sys.limit.max: unknown entry key unit"}},
		{"data entry that is empty, a boolean or a list", map[string]string{
			"hl/Sys.yaml": sys + "data:\n  a:\n  b: true\n  c:\n    - x\n",
		}, []string{"hl/Sys.yaml: Sys.a: bad entry", "hl/Sys.yaml: Sys.b: bad entry", "hl/Sys.yaml: Sys.c: bad entry"}},
		{"reference to a name that does not exist, in each place prose can be", map[string]string{
			"hl/Sys.yaml": "system: Sys\ndescription: Uses [Sys.A].\n" +
				"connects_to:\n  Sys.B: Talks to it, and to [Sys.C].\n" +
				"actors:\n  User: Asks [Sys.D].\n" +
				"must:\n  safe: Never tells [Sys.E].\n" +
				"data:\n  thing:\n    description: Held by [Sys.F].\n    fields:\n      part: Owned by [Sys.G].\n" +
				"behavior:\n  run: |\n    Starts from [Sys.H].\n    1. Call [Sys.I]:\n       a. then [Sys.J].\n",
		}, []string{
			"unresolved reference Sys.A (in Sys)", "unresolved reference Sys.B (in Sys)", "unresolved reference Sys.C (in Sys)",
			"unresolved reference Sys.D (in Sys.User)", "unresolved reference Sys.E (in Sys.safe)",
			"unresolved reference Sys.F (in Sys.thing)", "unresolved reference Sys.G (in Sys.thing)",
			"unresolved reference Sys.H (in Sys.run)", "unresolved reference Sys.I (in Sys.run)", "unresolved reference Sys.J (in Sys.run)",
		}},
		{"a reference across layers resolves", map[string]string{
			"hl/Sys.yaml":  "system: Sys\ndescription: Kept by [Sys.detail].\n",
			"fsl/Sys.yaml": sys + "data:\n  detail: Only in the FSL.\n",
		}, nil},
		{"square brackets that are not a name are left alone", map[string]string{
			"hl/Sys.yaml": "system: Sys\ndescription: Takes a list [a, b] and an index [0], or [see below].\n",
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, body := range tc.files {
				write(t, dir, rel, body)
			}
			m, err := Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			got := append([]string{}, m.Meta.Problems...)
			sort.Strings(got)
			for _, w := range tc.want {
				found := false
				for _, g := range got {
					found = found || strings.Contains(g, w)
				}
				if !found {
					t.Errorf("missing problem %q", w)
				}
			}
			if len(got) != len(tc.want) {
				t.Errorf("want %d problems, got %d:\n  %s", len(tc.want), len(got), strings.Join(got, "\n  "))
			}
		})
	}
}

// Some inputs are not a sysdef at all. Those stop the load with an error that
// names what is wrong, instead of producing a model.
func TestLoadErrors(t *testing.T) {
	t.Run("folder does not exist", func(t *testing.T) {
		if _, err := Load(t.TempDir() + "/nope"); err == nil {
			t.Error("no error")
		}
	})
	t.Run("folder has neither hl nor fsl", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "notes.txt", "hello")
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "no hl/ or fsl/ folder") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("file is not valid YAML", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "hl/Sys.yaml", "system: Sys\ndescription: [unclosed\n")
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "hl/Sys.yaml") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("only one layer is enough", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "fsl/Sys.yaml", sys)
		m, err := Load(dir)
		if err != nil || m.Meta.System != "Sys" || len(m.Meta.Problems) != 0 {
			t.Errorf("got %v %+v", err, m)
		}
	})
	t.Run("files that are not YAML are ignored", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "hl/Sys.yaml", sys)
		write(t, dir, "hl/notes.md", "# not a unit")
		write(t, dir, ".sysdef/spine/links.json", "{}")
		m, err := Load(dir)
		if err != nil || m.Meta.Files != 1 || len(m.Meta.Problems) != 0 {
			t.Errorf("got %v %+v", err, m.Meta)
		}
	})
}
