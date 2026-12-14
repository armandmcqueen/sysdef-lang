// Package model loads a sysdef (an hl/ and an fsl/ tree of YAML units) into one
// flat, joined structure: every named entity with its text per layer, and every
// reference with the sentence it sits in. It parses and pattern-matches only;
// nothing here interprets meaning.
package model

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var Layers = []string{"hl", "fsl"}

// The fields of a unit that hold named entries, in the order they are read.
var EntryFields = []string{"must", "must_not", "data", "behavior", "config"}

var unitFields = set("system", "component", "description", "external", "must", "must_not", "components", "connects_to", "data", "behavior", "config", "actors")
var entryKeys = set("description", "type", "fields", "default")

var refRe = regexp.MustCompile(`\[([A-Za-z][\w.-]*)\]`)
var stepRe = regexp.MustCompile(`^(\s*)(\d+)\.\s+(.*)$`)
var subStepRe = regexp.MustCompile(`^(\s+)([a-z])\.\s+(.*)$`)
var bulletRe = regexp.MustCompile(`^\s*-\s+`)

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

type Conn struct {
	Target string `json:"target"`
	Text   string `json:"text"`
}

type SubStep struct {
	N    string `json:"n"`
	Text string `json:"text"`
}

type Step struct {
	N      string    `json:"n"`
	Text   string    `json:"text"`
	Sub    []SubStep `json:"sub"`
	indent int
}

// Entry is a data or config entry: a description, and optionally a type, a default and fields.
type Entry struct {
	Description *string
	Type        *string
	Default     *string
	Fields      []Field
}

type Field struct {
	Name  string
	Entry *Entry
}

// MarshalJSON keeps the fields in the order the YAML wrote them.
func (e *Entry) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	n := 0
	put := func(k string, v any) {
		if n > 0 {
			b.WriteByte(',')
		}
		n++
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(v)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	if e.Description != nil {
		put("description", *e.Description)
	}
	if e.Type != nil {
		put("type", *e.Type)
	}
	if e.Default != nil {
		put("default", *e.Default)
	}
	if len(e.Fields) > 0 {
		var fb bytes.Buffer
		fb.WriteByte('{')
		for i, f := range e.Fields {
			if i > 0 {
				fb.WriteByte(',')
			}
			kb, _ := json.Marshal(f.Name)
			vb, _ := json.Marshal(f.Entry)
			fb.Write(kb)
			fb.WriteByte(':')
			fb.Write(vb)
		}
		fb.WriteByte('}')
		put("fields", json.RawMessage(fb.Bytes()))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Rec is what one layer says about one entity.
type Rec struct {
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"` // all prose of the entry, as one string

	// units and actors
	Description *string `json:"description,omitempty"`
	ConnectsTo  []Conn  `json:"connects_to,omitempty"`

	// units
	External   *bool    `json:"external,omitempty"`
	Components []string `json:"components,omitempty"`
	Actors     []string `json:"actors,omitempty"`
	Must       []string `json:"must,omitempty"`
	MustNot    []string `json:"must_not,omitempty"`
	Data       []string `json:"data,omitempty"`
	Behavior   []string `json:"behavior,omitempty"`
	Config     []string `json:"config,omitempty"`

	// behaviors
	Intro *string `json:"intro,omitempty"`
	Steps []Step  `json:"steps,omitempty"`

	// data and config
	Entry *Entry `json:"entry,omitempty"`
}

// List returns the names a unit owns under one entry field.
func (r *Rec) List(field string) *[]string {
	switch field {
	case "must":
		return &r.Must
	case "must_not":
		return &r.MustNot
	case "data":
		return &r.Data
	case "behavior":
		return &r.Behavior
	case "config":
		return &r.Config
	case "actors":
		return &r.Actors
	case "components":
		return &r.Components
	}
	return nil
}

type Entity struct {
	FQN    string          `json:"fqn"`
	Name   string          `json:"name"`
	Kind   string          `json:"kind"`
	Owner  *string         `json:"owner"`
	Layers map[string]*Rec `json:"layers"`
}

// Ref is one reference: a declared connection, or a [Name] in prose.
type Ref struct {
	Src      string `json:"src"`
	Layer    string `json:"layer"`
	Target   string `json:"target"`
	Via      string `json:"via"` // "connects_to" or "prose"
	Field    string `json:"field"`
	Sentence string `json:"sentence"`
	Step     string `json:"step,omitempty"`
	Path     string `json:"path,omitempty"`
}

type Meta struct {
	System     string                    `json:"system"`
	SourceHash string                    `json:"source_hash"`
	Files      int                       `json:"files"`
	Names      int                       `json:"names"`
	References int                       `json:"references"`
	Kinds      map[string]map[string]int `json:"kinds"`
	Words      map[string]int            `json:"words"`
	Problems   []string                  `json:"problems"`
	Findings   []string                  `json:"findings"`
}

type Model struct {
	Meta     Meta
	Entities map[string]*Entity
	Order    []string // entity names in the order they were first seen
	Refs     []Ref
}

// MarshalJSON writes entities in first-seen order, which is the order of the source.
func (m *Model) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(`{"meta":`)
	mb, err := json.Marshal(m.Meta)
	if err != nil {
		return nil, err
	}
	b.Write(mb)
	b.WriteString(`,"entities":{`)
	for i, fqn := range m.Order {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(fqn)
		eb, err := json.Marshal(m.Entities[fqn])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(eb)
	}
	b.WriteString(`},"refs":`)
	rb, _ := json.Marshal(m.Refs)
	b.Write(rb)
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Text returns the prose of an entity, FSL first: what a quote is checked against.
func (m *Model) Texts(fqn string) []string {
	e := m.Entities[fqn]
	if e == nil {
		return nil
	}
	var out []string
	for _, l := range []string{"fsl", "hl"} {
		if r := e.Layers[l]; r != nil {
			out = append(out, r.Text)
		}
	}
	return out
}

type pending struct{ layer, src, field, text, step, path string }

type loader struct {
	root     string
	m        *Model
	pend     []pending
	problems []string
	findings []string
	words    map[string]int
}

// Load reads <root>/hl and <root>/fsl. Structural problems are collected in
// Meta.Problems, not returned as an error; the error is for an unreadable tree.
func Load(root string) (*Model, error) {
	ld := &loader{root: root, m: &Model{Entities: map[string]*Entity{}}, words: map[string]int{}}
	hash := sha256.New()
	nfiles, found := 0, false
	for _, layer := range Layers {
		dir := filepath.Join(root, layer)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		found = true
		var files []string
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, ".yaml") {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		sort.Slice(files, func(i, j int) bool { return pathLess(files[i], files[j]) })
		for _, p := range files {
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			hash.Write([]byte(rel))
			hash.Write([]byte{0})
			hash.Write(raw)
			nfiles++
			var doc yaml.Node
			if err := yaml.Unmarshal(raw, &doc); err != nil {
				return nil, fmt.Errorf("%s: %w", rel, err)
			}
			if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
				ld.problem("%s: not a unit (expected a mapping)", rel)
				continue
			}
			u := doc.Content[0]
			fqn := str(get(u, "system"))
			if fqn == "" {
				fqn = str(get(u, "component"))
			}
			if fqn == "" {
				ld.problem("%s: no system or component name", rel)
				continue
			}
			if want := layer + "/" + strings.ReplaceAll(fqn, ".", "/") + ".yaml"; want != rel {
				ld.problem("%s: name %s does not match path", rel, fqn)
			}
			var owner *string
			if i := strings.LastIndex(fqn, "."); i >= 0 {
				o := fqn[:i]
				owner = &o
			}
			ld.walkUnit(layer, fqn, u, owner, rel, 1)
		}
	}
	if !found {
		return nil, fmt.Errorf("%s: no hl/ or fsl/ folder; a sysdef is a folder holding one or both", root)
	}
	ld.resolve()

	m := ld.m
	kinds := map[string]map[string]int{}
	for _, fqn := range m.Order {
		for layer, rec := range m.Entities[fqn].Layers {
			if kinds[layer] == nil {
				kinds[layer] = map[string]int{}
			}
			kinds[layer][rec.Kind]++
		}
	}
	system := ""
	for _, fqn := range m.Order {
		if m.Entities[fqn].Owner == nil {
			system = fqn
			break
		}
	}
	m.Meta = Meta{
		System: system, SourceHash: hex.EncodeToString(hash.Sum(nil))[:16], Files: nfiles,
		Names: len(m.Entities), References: len(m.Refs), Kinds: kinds, Words: ld.words,
		Problems: orEmpty(ld.problems), Findings: orEmpty(ld.findings),
	}
	return m, nil
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// pathLess orders paths part by part, so a folder comes before the file named after it.
func pathLess(a, b string) bool {
	pa, pb := strings.Split(filepath.ToSlash(a), "/"), strings.Split(filepath.ToSlash(b), "/")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

func (ld *loader) problem(format string, a ...any) {
	ld.problems = append(ld.problems, fmt.Sprintf(format, a...))
}

func (ld *loader) ent(fqn, kind string, owner *string) *Entity {
	e := ld.m.Entities[fqn]
	if e == nil {
		name := fqn
		if i := strings.LastIndex(fqn, "."); i >= 0 {
			name = fqn[i+1:]
		}
		e = &Entity{FQN: fqn, Name: name, Kind: kind, Owner: owner, Layers: map[string]*Rec{}}
		ld.m.Entities[fqn] = e
		ld.m.Order = append(ld.m.Order, fqn)
	} else if e.Kind != kind {
		// The same name can be one kind in the HL and another in the FSL (a requirement
		// the FSL describes as a behavior). Each layer keeps its own kind.
		ld.findings = append(ld.findings, fmt.Sprintf("%s is a %s in one layer and a %s in the other", fqn, e.Kind, kind))
	}
	return e
}

func (ld *loader) scan(layer, src, field, text, step, path string) {
	ld.pend = append(ld.pend, pending{layer, src, field, text, step, path})
}

func (ld *loader) conns(n *yaml.Node) []Conn {
	out := []Conn{}
	for _, kv := range pairs(n) {
		out = append(out, Conn{Target: kv.key, Text: norm(str(kv.val))})
	}
	return out
}

func (ld *loader) walkUnit(layer, fqn string, u *yaml.Node, owner *string, file string, line int) {
	e := ld.ent(fqn, "unit", owner)
	for _, kv := range pairs(u) {
		if !unitFields[kv.key] {
			ld.problem("%s: unknown field %s", file, kv.key)
		}
	}
	desc := strings.TrimSpace(str(get(u, "description")))
	ext := truthy(get(u, "external"))
	L := &Rec{Kind: "unit", File: file, Line: line, Description: &desc, External: &ext, ConnectsTo: ld.conns(get(u, "connects_to")),
		Components: []string{}, Actors: []string{}, Must: []string{}, MustNot: []string{}, Data: []string{}, Behavior: []string{}, Config: []string{}}
	if _, dup := e.Layers[layer]; dup {
		ld.problem("%s: %s is defined twice in the %s", file, fqn, strings.ToUpper(layer))
	}
	e.Layers[layer] = L
	parts := []string{desc}
	for _, c := range L.ConnectsTo {
		parts = append(parts, c.Text)
	}
	L.Text = strings.Join(parts, "\n")
	ld.words[layer] += words(L.Text)
	ld.scan(layer, fqn, "description", desc, "", "")
	for _, c := range L.ConnectsTo {
		ld.m.Refs = append(ld.m.Refs, Ref{Src: fqn, Layer: layer, Target: c.Target, Via: "connects_to", Field: "connects_to", Sentence: c.Text})
		ld.scan(layer, fqn, "connects_to", c.Text, "", "")
	}

	local := map[string]bool{}
	for _, kv := range pairs(get(u, "components")) {
		local[kv.key] = true
	}
	claim := func(name string) {
		if local[name] {
			ld.problem("%s: name %s used twice in %s", file, name, fqn)
		}
		local[name] = true
	}

	for _, kv := range pairs(get(u, "actors")) {
		afq := fqn + "." + kv.key
		ae := ld.ent(afq, "actor", &fqn)
		adesc, conns := "", []Conn{}
		if kv.val.Kind == yaml.MappingNode {
			for _, x := range pairs(kv.val) {
				if x.key != "description" && x.key != "connects_to" {
					ld.problem("%s: actor %s: unknown key %s", file, kv.key, x.key)
				}
			}
			adesc = str(get(kv.val, "description"))
			conns = ld.conns(get(kv.val, "connects_to"))
		} else {
			adesc = str(kv.val)
		}
		tp := []string{adesc}
		for _, c := range conns {
			tp = append(tp, c.Text)
		}
		d := strings.TrimSpace(adesc)
		ae.Layers[layer] = &Rec{Kind: "actor", File: file, Line: kv.line, Description: &d, ConnectsTo: conns, Text: strings.Join(tp, "\n")}
		ld.words[layer] += words(ae.Layers[layer].Text)
		L.Actors = append(L.Actors, afq)
		claim(kv.key)
		ld.scan(layer, afq, "description", adesc, "", "")
		for _, c := range conns {
			ld.m.Refs = append(ld.m.Refs, Ref{Src: afq, Layer: layer, Target: c.Target, Via: "connects_to", Field: "connects_to", Sentence: c.Text})
		}
	}

	for _, f := range EntryFields {
		for _, kv := range pairs(get(u, f)) {
			kfq := fqn + "." + kv.key
			ke := ld.ent(kfq, f, &fqn)
			claim(kv.key)
			text := strings.TrimSpace(entryText(kv.val, ""))
			rec := &Rec{Kind: f, File: file, Line: kv.line, Text: text}
			ld.words[layer] += words(text)
			switch f {
			case "behavior":
				if kv.val.Kind != yaml.ScalarNode {
					ld.problem("%s: %s must be prose", file, kfq)
				}
				intro, steps := parseSteps(text)
				rec.Intro, rec.Steps = &intro, steps
				ld.scan(layer, kfq, f, intro, "", "")
				for _, s := range steps {
					ld.scan(layer, kfq, f, s.Text, s.N, "")
					for _, x := range s.Sub {
						ld.scan(layer, kfq, f, x.Text, s.N+x.N, "")
					}
				}
			case "data", "config":
				ld.checkEntry(kv.val, file, kfq)
				rec.Entry = shapeEntry(kv.val)
				ld.scanEntry(layer, kfq, f, kv.val, "")
			default:
				if kv.val.Kind != yaml.ScalarNode {
					ld.problem("%s: %s must be prose", file, kfq)
				}
				ld.scan(layer, kfq, f, text, "", "")
			}
			ke.Layers[layer] = rec
			lst := L.List(f)
			*lst = append(*lst, kfq)
		}
	}

	for _, kv := range pairs(get(u, "components")) {
		cfq := fqn + "." + kv.key
		L.Components = append(L.Components, cfq)
		if isNull(kv.val) {
			ld.ent(cfq, "unit", &fqn) // has its own file; filled in when that file is read
			p := filepath.Join(ld.root, layer, filepath.FromSlash(strings.ReplaceAll(cfq, ".", "/")+".yaml"))
			if _, err := os.Stat(p); err != nil {
				ld.problem("%s: no file for %s", file, cfq)
			}
		} else if kv.val.Kind == yaml.MappingNode {
			ld.walkUnit(layer, cfq, kv.val, &fqn, file, kv.line)
		} else {
			ld.problem("%s: component %s must be empty (own file) or a unit", file, cfq)
		}
	}
}

func (ld *loader) checkEntry(n *yaml.Node, file, where string) {
	switch n.Kind {
	case yaml.MappingNode:
		for _, kv := range pairs(n) {
			if !entryKeys[kv.key] {
				ld.problem("%s: %s: unknown entry key %s", file, where, kv.key)
			}
		}
		for _, kv := range pairs(get(n, "fields")) {
			ld.checkEntry(kv.val, file, where+"."+kv.key)
		}
	case yaml.ScalarNode:
		if n.Tag == "!!null" || n.Tag == "!!bool" {
			ld.problem("%s: %s: bad entry", file, where)
		}
	default:
		ld.problem("%s: %s: bad entry", file, where)
	}
}

// scanEntry queues a data/config entry piece by piece, so a match is never shown
// with a neighbouring field's text.
func (ld *loader) scanEntry(layer, src, kind string, n *yaml.Node, path string) {
	p := func(part string) string {
		if path == "" {
			return part
		}
		return path + "." + part
	}
	if n.Kind == yaml.MappingNode {
		if d := get(n, "description"); !isNull(d) {
			ld.scan(layer, src, kind, str(d), "", p("description"))
		}
		if t := get(n, "type"); !isNull(t) {
			ld.scan(layer, src, kind, str(t), "", p("type"))
		}
		if d := get(n, "default"); d != nil {
			ld.scan(layer, src, kind, str(d), "", p("default"))
		}
		for _, kv := range pairs(get(n, "fields")) {
			ld.scanEntry(layer, src, kind, kv.val, p("fields."+kv.key))
		}
	} else if !isNull(n) {
		if path == "" {
			path = "description"
		}
		ld.scan(layer, src, kind, str(n), "", path)
	}
}

// resolve turns [Name] in prose into references, now that every name is known.
func (ld *loader) resolve() {
	m := ld.m
	for _, p := range ld.pend {
		for _, sent := range Sentences(p.text) {
			for _, mm := range refRe.FindAllStringSubmatch(sent, -1) {
				if _, ok := m.Entities[mm[1]]; ok {
					m.Refs = append(m.Refs, Ref{Src: p.src, Layer: p.layer, Target: mm[1], Via: "prose", Field: p.field, Sentence: sent, Step: p.step, Path: p.path})
				} else {
					e := m.Entities[p.src]
					ld.problem("%s: unresolved reference %s (in %s)", e.Layers[p.layer].File, mm[1], p.src)
				}
			}
		}
	}
	for _, r := range m.Refs {
		if r.Via == "connects_to" {
			if _, ok := m.Entities[r.Target]; !ok {
				ld.problem("%s: unresolved reference %s (in %s)", m.Entities[r.Src].Layers[r.Layer].File, r.Target, r.Src)
			}
		}
	}
	for _, fqn := range m.Order {
		if len(m.Entities[fqn].Layers) == 0 {
			ld.problem("%s: listed under components but has no file in either layer", fqn)
		}
	}
}

// ---- text ------------------------------------------------------------------

func norm(s string) string { return strings.Join(strings.Fields(s), " ") }

func words(s string) int { return len(strings.Fields(s)) }

// Sentences is a rough split, good enough to show the context around a match:
// after . ! ? or ; when the next word starts like a sentence.
func Sentences(text string) []string {
	flat := norm(text)
	var out []string
	start := 0
	for i := 0; i+2 < len(flat); i++ {
		if strings.IndexByte(".!?;", flat[i]) < 0 || flat[i+1] != ' ' {
			continue
		}
		c := flat[i+2]
		if (c >= 'A' && c <= 'Z') || strings.IndexByte("[`(\"'", c) >= 0 {
			out = append(out, flat[start:i+1])
			start = i + 2
		}
	}
	if start < len(flat) {
		out = append(out, flat[start:])
	}
	return out
}

// parseSteps splits a behavior's prose into an intro and numbered steps, with
// lettered sub-steps. A step starts at a line beginning "N."; a sub-step at an
// indented "a.". Text is kept verbatim with whitespace collapsed, so a quote
// from it still matches the source.
func parseSteps(text string) (string, []Step) {
	var intro []string
	steps := []Step{}
	cur, sub := -1, -1
	for _, line := range strings.Split(text, "\n") {
		m := stepRe.FindStringSubmatch(line)
		ms := subStepRe.FindStringSubmatch(line)
		switch {
		case m != nil && (cur < 0 || len(m[1]) <= steps[cur].indent):
			steps = append(steps, Step{N: m[2], Text: m[3], Sub: []SubStep{}, indent: len(m[1])})
			cur, sub = len(steps)-1, -1
		case ms != nil && cur >= 0:
			steps[cur].Sub = append(steps[cur].Sub, SubStep{N: ms[2], Text: ms[3]})
			sub = len(steps[cur].Sub) - 1
		case cur < 0:
			intro = append(intro, line)
		default:
			// A "- " line inside a step is a bullet and keeps its own line;
			// anything else is a wrapped continuation.
			sep := " "
			if bulletRe.MatchString(line) {
				sep = "\n"
			}
			if sub >= 0 {
				steps[cur].Sub[sub].Text += sep + strings.TrimSpace(line)
			} else {
				steps[cur].Text += sep + strings.TrimSpace(line)
			}
		}
	}
	tidy := func(t string) string {
		ps := strings.Split(t, "\n")
		for i := range ps {
			ps[i] = norm(ps[i])
		}
		return strings.Join(ps, "\n")
	}
	for i := range steps {
		steps[i].Text = tidy(steps[i].Text)
		for j := range steps[i].Sub {
			steps[i].Sub[j].Text = tidy(steps[i].Sub[j].Text)
		}
	}
	return norm(strings.Join(intro, "\n")), steps
}

// entryText is all prose inside an entry as one string. Descriptions are bare;
// types, defaults and fields keep their key as a label so the text still reads.
func entryText(n *yaml.Node, key string) string {
	if isNull(n) {
		return ""
	}
	if n.Kind == yaml.MappingNode {
		var parts []string
		for _, kv := range pairs(n) {
			if kv.key == "fields" && len(pairs(kv.val)) == 0 {
				continue
			}
			parts = append(parts, entryText(kv.val, kv.key))
		}
		return strings.Join(parts, "\n")
	}
	v := str(n)
	if key == "" || key == "description" {
		return v
	}
	return key + ": " + v
}

func shapeEntry(n *yaml.Node) *Entry {
	if n.Kind != yaml.MappingNode {
		d := str(n)
		return &Entry{Description: &d}
	}
	e := &Entry{}
	for _, k := range []string{"description", "type", "default"} {
		v := get(n, k)
		if v == nil {
			continue
		}
		s := str(v)
		if isNull(v) {
			s = "null"
		}
		switch k {
		case "description":
			e.Description = &s
		case "type":
			e.Type = &s
		case "default":
			e.Default = &s
		}
	}
	for _, kv := range pairs(get(n, "fields")) {
		e.Fields = append(e.Fields, Field{Name: kv.key, Entry: shapeEntry(kv.val)})
	}
	return e
}

// ---- YAML helpers (the node tree keeps key order and line numbers) -----------

type kv struct {
	key  string
	val  *yaml.Node
	line int
}

func pairs(n *yaml.Node) []kv {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	out := make([]kv, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		out = append(out, kv{n.Content[i].Value, n.Content[i+1], n.Content[i].Line})
	}
	return out
}

func get(n *yaml.Node, key string) *yaml.Node {
	for _, p := range pairs(n) {
		if p.key == key {
			return p.val
		}
	}
	return nil
}

func isNull(n *yaml.Node) bool {
	return n == nil || (n.Kind == yaml.ScalarNode && n.Tag == "!!null")
}

func truthy(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!bool" && strings.EqualFold(n.Value, "true")
}

// str is a node as text: a scalar's value, or JSON for a list or mapping.
func str(n *yaml.Node) string {
	if isNull(n) {
		return ""
	}
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!bool" {
			return strings.ToLower(n.Value)
		}
		return n.Value
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}
