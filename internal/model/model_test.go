package model

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestExamplesLoadClean(t *testing.T) {
	for name, want := range map[string]Meta{
		"openclaw":   {System: "OpenClaw", Files: 18, Names: 111, References: 125},
		"fileserver": {System: "FileServer", Files: 8, Names: 20, References: 27},
	} {
		m, err := Load(filepath.Join("..", "..", "examples", name))
		if err != nil {
			t.Fatal(err)
		}
		got := m.Meta
		if got.System != want.System || got.Files != want.Files || got.Names != want.Names || got.References != want.References {
			t.Errorf("%s: got %s %d files %d names %d refs", name, got.System, got.Files, got.Names, got.References)
		}
		if len(got.Problems) != 0 {
			t.Errorf("%s: problems: %v", name, got.Problems)
		}
		if _, err := json.Marshal(m); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseSteps(t *testing.T) {
	intro, steps := parseSteps(`Runs when a request arrives.
1. Read the request
   line, wrapped.
2. Decide:
   a. if small, answer.
   b. otherwise
      queue it.
   - a bullet
3. Reply.`)
	if intro != "Runs when a request arrives." {
		t.Errorf("intro: %q", intro)
	}
	type flat struct {
		n, text string
		sub     []SubStep
	}
	var got []flat
	for _, s := range steps {
		got = append(got, flat{s.N, s.Text, s.Sub})
	}
	want := []flat{
		{"1", "Read the request line, wrapped.", []SubStep{}},
		{"2", "Decide:", []SubStep{{"a", "if small, answer."}, {"b", "otherwise queue it.\n- a bullet"}}},
		{"3", "Reply.", []SubStep{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps:\n got %#v\nwant %#v", got, want)
	}
}

func TestSentences(t *testing.T) {
	got := Sentences("Reads `a.b` first. Then [X.y] runs; (maybe) twice.  Costs 1.5 ms. done")
	want := []string{"Reads `a.b` first.", "Then [X.y] runs;", "(maybe) twice.", "Costs 1.5 ms. done"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}
