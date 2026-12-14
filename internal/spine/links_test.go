package spine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

// kioskCopy is a private copy of the fixture, so a test can add a links file or edit the YAML.
func kioskCopy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "testdata", "kiosk"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func load(t *testing.T, root string) *model.Model {
	t.Helper()
	m, err := model.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func writeLinks(t *testing.T, root, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(LinksPath(root)), 0o755)
	if err := os.WriteFile(LinksPath(root), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const req = "Kiosk.charge_without_ticket" // the HL requirement the cites below are for

// One cite per rule of the quote check. The reader shows a link only when this
// returns "", so every way a link can be wrong needs a case here.
func TestQuoteCheck(t *testing.T) {
	m := load(t, kioskCopy(t))
	cases := []struct {
		name string
		c    Cite
		want string
	}{
		{"words from the entity's text", Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "only held, not charged, until the printer reports success"}, ""},
		{"words from the cited step", Cite{FQN: "Kiosk.Till.purchase", Step: "1", Quote: "Place a hold on the card"}, ""},
		{"words from a sub-step", Cite{FQN: "Kiosk.Till.purchase", Step: "2b", Quote: "release the hold so the visitor is not charged"}, ""},
		{"a behavior quoted without naming a step", Cite{FQN: "Kiosk.Till.purchase", Quote: "release the hold so the visitor is not charged"}, ""},
		{"line breaks and extra spaces do not matter", Cite{FQN: "Kiosk.Till.purchase", Quote: "  Ask [Kiosk.Printer.print]\n   for a ticket:\n a. if it succeeds  "}, ""},
		{"parts joined with three dots, in order", Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "The card is only held ... until the printer reports success"}, ""},
		{"parts joined with an ellipsis character", Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "The card is only held … reports success."}, ""},
		{"an entity only in the HL can be cited", Cite{FQN: "Kiosk.Ledger", Quote: "Keeps the record of sales"}, ""},
		{"a data field's text can be cited", Cite{FQN: "Kiosk.Till.sale", Quote: "The printed ticket number"}, ""},

		{"parts in the wrong order", Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "until the printer reports success ... The card is only held"}, "quote is not in this entity's text"},
		{"a paraphrase", Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "the card is held and not charged until printing works"}, "quote is not in this entity's text"},
		{"different capitalisation", Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "the card is only held"}, "quote is not in this entity's text"},
		{"words from another step", Cite{FQN: "Kiosk.Till.purchase", Step: "1", Quote: "release the hold so the visitor is not charged"}, "quote is not in the cited step"},
		{"words from another entity", Cite{FQN: "Kiosk.Till.capture_twice", Quote: "only held, not charged"}, "quote is not in this entity's text"},
		{"a step that does not exist", Cite{FQN: "Kiosk.Till.purchase", Step: "9", Quote: "Place a hold on the card"}, "no such step"},
		{"a step on an entity that has none", Cite{FQN: "Kiosk.Till.capture_twice", Step: "1", Quote: "never captured more than once"}, "no such step"},
		{"a name that does not exist", Cite{FQN: "Kiosk.Till.nothing", Quote: "Place a hold on the card"}, "no entity with this name"},
		{"no quote", Cite{FQN: "Kiosk.Till.purchase"}, "quote is missing or too short"},
		{"a quote under eight characters", Cite{FQN: "Kiosk.Till.purchase", Quote: "a hold"}, "quote is missing or too short"},
		{"only dots and spaces", Cite{FQN: "Kiosk.Till.purchase", Quote: " ... … ... "}, "quote is missing or too short"},
		{"the requirement cited as its own evidence", Cite{FQN: req, Quote: "A visitor is never charged"}, "cites the requirement itself"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := citeProblem(m, req, tc.c); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Check sorts a whole file into what the reader shows and what it does not.
func TestCheckSortsAFile(t *testing.T) {
	m := load(t, kioskCopy(t))
	good := Cite{FQN: "Kiosk.Till.purchase", Step: "2b", Quote: "release the hold so the visitor is not charged"}
	bad := Cite{FQN: "Kiosk.Till.purchase", Quote: "refunds the visitor straight away"}
	fslReq := Cite{FQN: "Kiosk.Till.hold_before_capture", Quote: "The card is only held, not charged"}
	hlReq := Cite{FQN: "Kiosk.Till.refund_on_failure", Quote: "A payment is refunded when printing fails"}

	rep := Check(m, &Links{Version: 1, GeneratedBy: "test", Items: []Item{
		{Req: req, RefinedBy: []Cite{fslReq, hlReq, good}, MetBy: []Cite{good, bad}},
		{Req: "Kiosk.ticket_for_every_payment"},           // an item with nothing found is fine
		{Req: req, MetBy: []Cite{good}},                   // listed twice
		{Req: "Kiosk.Till.hold_before_capture"},           // a requirement, but in the FSL
		{Req: "Kiosk.Till.purchase", MetBy: []Cite{good}}, // not a requirement
		{Req: "Kiosk.no_such_thing"},
	}})

	wantKept := []Item{
		{Req: req, RefinedBy: []Cite{fslReq}, MetBy: []Cite{good}},
		{Req: "Kiosk.ticket_for_every_payment", RefinedBy: []Cite{}, MetBy: []Cite{}},
	}
	if !reflect.DeepEqual(rep.Kept.Items, wantKept) || rep.Kept.GeneratedBy != "test" {
		t.Errorf("kept:\n got %+v\nwant %+v", rep.Kept.Items, wantKept)
	}
	// refined_by must point at an FSL requirement: an HL one and a behavior are refused.
	var why []string
	for _, f := range rep.Failures {
		why = append(why, f.List+" "+f.Cite.FQN+": "+f.Why)
	}
	wantWhy := []string{
		"refined_by Kiosk.Till.refund_on_failure: not a requirement in the FSL",
		"refined_by Kiosk.Till.purchase: not a requirement in the FSL",
		"met_by Kiosk.Till.purchase: quote is not in this entity's text",
	}
	if !reflect.DeepEqual(why, wantWhy) || rep.Cites != 5 {
		t.Errorf("failures (%d cites):\n got %q\nwant %q", rep.Cites, why, wantWhy)
	}
	wantBad := []string{req, "Kiosk.Till.hold_before_capture", "Kiosk.Till.purchase", "Kiosk.no_such_thing"}
	if !reflect.DeepEqual(rep.BadItems, wantBad) {
		t.Errorf("bad items: %q", rep.BadItems)
	}
	// The kiosk has three HL requirements; one has no item.
	if rep.Requested != 3 || !reflect.DeepEqual(rep.Missing, []string{"Kiosk.Till.refund_on_failure"}) {
		t.Errorf("requested %d, missing %q", rep.Requested, rep.Missing)
	}
}

func TestReadLinks(t *testing.T) {
	root := kioskCopy(t)
	if _, err := ReadLinks(root); !os.IsNotExist(err) {
		t.Errorf("no file: got %v", err)
	}
	// An agent may write a step as text or as a bare number.
	writeLinks(t, root, `{"version":1,"items":[{"req":"R","met_by":[{"fqn":"A","step":2,"quote":"q"},{"fqn":"A","step":"2b","quote":"q"},{"fqn":"A","quote":"q"}]}]}`)
	l, err := ReadLinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Items[0].MetBy; got[0].Step != "2" || got[1].Step != "2b" || got[2].Step != "" {
		t.Errorf("steps: %+v", got)
	}
	for name, body := range map[string]string{
		"not JSON":              `{"items": [`,
		"a step that is a list": `{"items":[{"req":"R","met_by":[{"fqn":"A","step":[1],"quote":"q"}]}]}`,
		"items is not a list":   `{"items": "none"}`,
	} {
		writeLinks(t, root, body)
		if _, err := ReadLinks(root); err == nil || !strings.Contains(err.Error(), "links.json") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// The skill is the contract with the agent: what it says the file looks like must
// be what the tool reads, and the example in it must be valid.
func TestSkillDescribesTheFileTheToolReads(t *testing.T) {
	if !strings.HasPrefix(Skill, "---\nname: sysdef-spine-links\n") {
		t.Error("skill has no SKILL.md frontmatter")
	}
	for _, must := range []string{".sysdef/spine/links.json", "refined_by", "met_by", "sysdef spine links check"} {
		if !strings.Contains(Skill, must) {
			t.Errorf("skill does not mention %q", must)
		}
	}
	// Every ```json block in the skill must parse as a links file with at least one item.
	blocks := strings.Split(Skill, "```json\n")[1:]
	if len(blocks) == 0 {
		t.Fatal("skill has no json example")
	}
	for _, b := range blocks {
		var l Links
		dec := json.NewDecoder(strings.NewReader(b[:strings.Index(b, "```")]))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&l); err != nil || len(l.Items) == 0 {
			t.Errorf("example does not parse as a links file: %v", err)
		}
	}
}
