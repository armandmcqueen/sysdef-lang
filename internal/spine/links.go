package spine

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

// Skill is the instruction an agent follows to write the links file.
//
//go:embed skill.md
var Skill string

// LinksPath is where the links file of a sysdef lives.
func LinksPath(root string) string { return filepath.Join(root, ".sysdef", "spine", "links.json") }

// StepID accepts "3", "3a" or a bare number.
type StepID string

func (s *StepID) UnmarshalJSON(b []byte) error {
	var str string
	if json.Unmarshal(b, &str) == nil {
		*s = StepID(str)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("step must be text or a number")
	}
	*s = StepID(n.String())
	return nil
}

// Cite is one claim an agent read from the text: this entity (or this step of it) says this.
type Cite struct {
	FQN   string `json:"fqn"`
	Step  StepID `json:"step,omitempty"`
	Quote string `json:"quote"`
}

type Item struct {
	Req       string `json:"req"`
	RefinedBy []Cite `json:"refined_by"`
	MetBy     []Cite `json:"met_by"`
}

type Links struct {
	Version     int    `json:"version"`
	GeneratedBy string `json:"generated_by,omitempty"`
	Items       []Item `json:"items"`
}

// Failure is a link the reader will not show, and why.
type Failure struct {
	Req, List string
	Cite      Cite
	Why       string
}

// Report is the result of checking a links file against the sysdef.
type Report struct {
	Kept      *Links // only the links that passed
	Cites     int
	Failures  []Failure
	BadItems  []string // items whose "req" is not an HL requirement
	Missing   []string // HL requirements with no item
	Requested int      // HL requirements in the sysdef
}

func ReadLinks(root string) (*Links, error) {
	raw, err := os.ReadFile(LinksPath(root))
	if err != nil {
		return nil, err
	}
	var l Links
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", LinksPath(root), err)
	}
	return &l, nil
}

func isReq(m *model.Model, fqn, layer string) bool {
	e := m.Entities[fqn]
	if e == nil || e.Layers[layer] == nil {
		return false
	}
	k := e.Layers[layer].Kind
	return k == "must" || k == "must_not"
}

// Check keeps a link only if its entity exists, its step exists, and its quote is
// in that entity's (or that step's) text word for word.
func Check(m *model.Model, l *Links) *Report {
	rep := &Report{Kept: &Links{Version: l.Version, GeneratedBy: l.GeneratedBy, Items: []Item{}}}
	seen := map[string]bool{}
	for _, it := range l.Items {
		if !isReq(m, it.Req, "hl") || seen[it.Req] {
			rep.BadItems = append(rep.BadItems, it.Req)
			continue
		}
		seen[it.Req] = true
		kept := Item{Req: it.Req, RefinedBy: []Cite{}, MetBy: []Cite{}}
		for _, c := range it.RefinedBy {
			rep.Cites++
			why := citeProblem(m, it.Req, c)
			if why == "" && !isReq(m, c.FQN, "fsl") {
				why = "not a requirement in the FSL"
			}
			if why != "" {
				rep.Failures = append(rep.Failures, Failure{it.Req, "refined_by", c, why})
			} else {
				kept.RefinedBy = append(kept.RefinedBy, c)
			}
		}
		for _, c := range it.MetBy {
			rep.Cites++
			if why := citeProblem(m, it.Req, c); why != "" {
				rep.Failures = append(rep.Failures, Failure{it.Req, "met_by", c, why})
			} else {
				kept.MetBy = append(kept.MetBy, c)
			}
		}
		rep.Kept.Items = append(rep.Kept.Items, kept)
	}
	for _, fqn := range m.Order {
		if isReq(m, fqn, "hl") {
			rep.Requested++
			if !seen[fqn] {
				rep.Missing = append(rep.Missing, fqn)
			}
		}
	}
	return rep
}

func citeProblem(m *model.Model, req string, c Cite) string {
	e := m.Entities[c.FQN]
	if e == nil {
		return "no entity with this name"
	}
	if c.FQN == req {
		return "cites the requirement itself"
	}
	var hay []string
	if c.Step != "" {
		for _, rec := range e.Layers {
			for _, s := range rec.Steps {
				if s.N == string(c.Step) {
					hay = append(hay, s.Text)
				}
				for _, x := range s.Sub {
					if s.N+x.N == string(c.Step) {
						hay = append(hay, x.Text)
					}
				}
			}
		}
		if hay == nil {
			return "no such step"
		}
	} else {
		for _, rec := range e.Layers {
			hay = append(hay, rec.Text)
		}
	}
	// The quote may join parts of the text with "..."; each part must appear, in order.
	var pieces []string
	total := 0
	for _, p := range strings.Split(strings.ReplaceAll(c.Quote, "…", "..."), "...") {
		if p = strings.Trim(squash(p), " .,;:"); p != "" {
			pieces = append(pieces, p)
			total += len(p)
		}
	}
	if total < 8 {
		return "quote is missing or too short"
	}
	for _, h := range hay {
		h, pos, ok := squash(h), 0, true
		for _, p := range pieces {
			i := strings.Index(h[pos:], p)
			if i < 0 {
				ok = false
				break
			}
			pos += i + len(p)
		}
		if ok {
			return ""
		}
	}
	if c.Step != "" {
		return "quote is not in the cited step"
	}
	return "quote is not in this entity's text"
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

// servedLinks is what the page gets: only links that pass the check, or nil when
// there is no file or nothing in it passes.
func servedLinks(root string, m *model.Model) (*Links, error) {
	l, err := ReadLinks(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	kept := Check(m, l).Kept
	for _, it := range kept.Items {
		if len(it.RefinedBy)+len(it.MetBy) > 0 {
			return kept, nil
		}
	}
	return nil, nil
}
