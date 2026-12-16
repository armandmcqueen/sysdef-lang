package structure

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

func load(t *testing.T, parts ...string) *model.Model {
	t.Helper()
	m, err := model.Load(filepath.Join(append([]string{"..", ".."}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func names(links []*Link, out bool) string {
	var xs []string
	for _, l := range links {
		if out {
			xs = append(xs, l.To)
		} else {
			xs = append(xs, l.From)
		}
	}
	return strings.Join(xs, " ")
}

// What the agent reads is the interface, so the whole output is pinned.
func TestTreeOutput(t *testing.T) {
	m := load(t, "testdata", "kiosk")
	for layer, want := range map[string]string{
		"hl": `Kiosk (HL, the intent): 5 units, 2 actors, 5 connections between them
-> N: how many other units it refers to. <- N: how many refer to it. Both include everything inside the unit, and count each unit at the other end separately, at any level.

Kiosk [6 parts]: A ticket kiosk.
  Till [-> 1]: Takes payment and asks the [Kiosk.Printer] for a ticket.
  Printer [-> 1, <- 2]: Prints tickets.
  Ledger [<- 1]: Keeps the record of sales.
  PaperVendor (external) [<- 1]: Supplies paper rolls.
  Visitor (actor) [<- 1]: A person buying a ticket.
  Auditor (actor) [-> 1]: Reviews the sales record.
`,
		"fsl": `Kiosk (FSL, the implementation): 3 units, 2 connections between them
-> N: how many other units it refers to. <- N: how many refer to it. Both include everything inside the unit, and count each unit at the other end separately, at any level.

Kiosk [2 parts]: The kiosk as built.
  Till [-> 1, <- 1]: Takes card payments and records each [Kiosk.Till.sale].
  Printer [-> 1, <- 1]: Drives the thermal printer.
`,
	} {
		var b bytes.Buffer
		Look(m, layer).Tree(&b, "Kiosk", 0)
		if b.String() != want {
			t.Errorf("%s tree:\n%s\nwant:\n%s", layer, b.String(), want)
		}
	}
}

func TestTreeDepthAndSubtree(t *testing.T) {
	v := Look(load(t, "examples", "openclaw"), "hl")
	var top, gate bytes.Buffer
	v.Tree(&top, v.Root, 1)
	if s := top.String(); !strings.Contains(s, "Gateway [8 parts, not shown") || strings.Contains(s, "Telegram:") || strings.Contains(s, "    ") {
		t.Errorf("depth 1 shows the wrong lines:\n%s", s)
	}
	v.Tree(&gate, "OpenClaw.Gateway", 0)
	if s := gate.String(); !strings.Contains(s, "\nOpenClaw.Gateway [8 parts") || !strings.Contains(s, "\n    Telegram [") || strings.Contains(s, "ModelProvider (external)") {
		t.Errorf("the subtree shows the wrong lines:\n%s", s)
	}
}

func TestAViewHoldsWhatTheLayerNamesButDoesNotDefine(t *testing.T) {
	m := load(t, "examples", "openclaw")
	v := Look(m, "fsl")
	// The FSL refers to the host and the owner, which only the HL describes.
	for _, f := range []string{"OpenClaw.Host", "OpenClaw.Owner"} {
		if !v.Has(f) || !v.Borrowed(f) {
			t.Errorf("%s: in view %v, borrowed %v; want both", f, v.Has(f), v.Borrowed(f))
		}
	}
	if v.Borrowed("OpenClaw.Gateway.Access") {
		t.Error("Access is defined in the FSL, so it is not borrowed")
	}
	if Look(m, "hl").Borrowed("OpenClaw.Host") {
		t.Error("the HL defines Host")
	}
	for f := range m.Entities {
		if v.IsNode(f) && f != v.Root && !v.Within(f, v.Root) {
			t.Errorf("%s is in view but not under the root", f)
		}
	}
}

func TestConnectionsAroundAUnitCountWhatIsInsideIt(t *testing.T) {
	v := Look(load(t, "examples", "openclaw"), "hl")
	uses, usedBy := v.Around("OpenClaw.Gateway")
	if got := names(uses, true); got != "OpenClaw.Host OpenClaw.ChatService OpenClaw.ModelProvider OpenClaw.Owner" {
		t.Errorf("Gateway uses %s", got)
	}
	if got := names(usedBy, false); got != "OpenClaw.Cli" {
		t.Errorf("Gateway is used by %s", got)
	}
	if uses[0].Declared != 3 { // Sessions, Tools and Workspace each declare it
		t.Errorf("Gateway -> Host: %d declared, want 3", uses[0].Declared)
	}
	// Every reference in the layer between two different nodes is counted exactly once overall.
	total := 0
	for _, l := range v.links {
		total += l.N()
	}
	want := 0
	for _, r := range v.M.Refs {
		if r.Layer == "hl" && v.NodeOf(r.Src) != v.NodeOf(r.Target) {
			want++
		}
	}
	if total != want {
		t.Errorf("links hold %d references, the layer has %d", total, want)
	}
}

func TestLinksOutput(t *testing.T) {
	m := load(t, "testdata", "kiosk")
	var b bytes.Buffer
	Look(m, "fsl").Links(&b, "Kiosk", 1)
	if want := "\nTill <-> Printer  2 mentioned; back: 1 mentioned\n"; !strings.HasSuffix(b.String(), want) {
		t.Errorf("a two-way pair should be one line:\n%s", b.String())
	}
	b.Reset()
	v := Look(load(t, "examples", "openclaw"), "hl")
	v.Links(&b, "OpenClaw.Gateway", 2)
	s := b.String()
	if !strings.Contains(s, "; showing the 2 with 2 or more in one direction") || !strings.Contains(s, "\nQueue -> Agent  1 declared, 1 mentioned\n") || strings.Contains(s, "Workspace") {
		t.Errorf("--min 2 shows the wrong lines:\n%s", s)
	}
	b.Reset()
	v.Links(&b, "OpenClaw.Gateway", 1)
	if s := b.String(); !strings.Contains(s, "\nOpenClaw.Cli -> ControlApi  1 declared\n") || !strings.Contains(s, "\n(Gateway itself) -> Queue  1 mentioned\n") {
		t.Errorf("outside ends are full names, the unit itself is marked:\n%s", s)
	}
	b.Reset()
	v.BetweenText(&b, "OpenClaw.Gateway.Queue", "OpenClaw.Gateway.Agent")
	if s := b.String(); !strings.Contains(s, "declared by OpenClaw.Gateway.Queue, to OpenClaw.Gateway.Agent: Starts runs, steers them and aborts them.") {
		t.Errorf("the sentence behind the connection is missing:\n%s", s)
	}
}

func TestShow(t *testing.T) {
	m := load(t, "testdata", "kiosk")
	var b bytes.Buffer
	Show(&b, m, "Kiosk.Till", model.Layers)
	hl, fsl, ok := strings.Cut(b.String(), "== FSL, the implementation ==")
	if !ok || !strings.Contains(hl, "== HL, the intent ==") {
		t.Fatalf("each layer should have its own section:\n%s", b.String())
	}
	if !strings.Contains(hl, "refund_on_failure") || strings.Contains(hl, "hold_before_capture") || !strings.Contains(fsl, "hold_before_capture") {
		t.Errorf("a layer's section holds the other layer's entries:\n%s", b.String())
	}
	b.Reset()
	Show(&b, m, "Kiosk.Till.sale", []string{"fsl"})
	if s := b.String(); !strings.Contains(s, "field amount:\n  Price in cents.\n  type: integer\n") || !strings.Contains(s, "Kiosk.Till: ") {
		t.Errorf("a data entry shows its fields and what refers to it:\n%s", s)
	}
}

func TestRulesAndFind(t *testing.T) {
	m := load(t, "testdata", "kiosk")
	var b bytes.Buffer
	Look(m, "hl").Rules(&b, "Kiosk", false)
	if want := `== HL, the intent ==

Kiosk
  must ticket_for_every_payment: Every accepted payment produces exactly one printed ticket.
  must not charge_without_ticket: A visitor is never charged when no ticket can be printed.

Kiosk.Till
  must refund_on_failure: A payment is refunded when printing fails.

3 requirements. A requirement on a unit applies to everything inside it.
`; b.String() != want {
		t.Errorf("rules:\n%s\nwant:\n%s", b.String(), want)
	}
	b.Reset()
	Look(m, "fsl").Rules(&b, "Kiosk.Till", true)
	if s := b.String(); !strings.Contains(s, "capture_twice") || strings.Contains(s, "hold_before_capture") {
		t.Errorf("--must-not shows the wrong rules:\n%s", s)
	}
	b.Reset()
	if n := Find(&b, m, "HOLD", []string{"fsl"}); n != 4 {
		t.Errorf("found %d, want 4:\n%s", n, b.String())
	}
	if s := b.String(); !strings.Contains(s, "named (2):\n  Kiosk.Till.hold_before_capture (must)") || !strings.Contains(s, "Kiosk.Till.purchase (behavior): ") {
		t.Errorf("find:\n%s", s)
	}
}

func TestAUnitWinsOverAnEntryOfTheSameName(t *testing.T) {
	e := func(kind string) *model.Entity { return &model.Entity{Kind: kind} }
	m := &model.Model{Entities: map[string]*model.Entity{"S.Hooks": e("unit"), "S.Hooks.hooks": e("data"), "S.A.Run": e("unit"), "S.B.Run": e("unit")},
		Order: []string{"S.Hooks", "S.Hooks.hooks", "S.A.Run", "S.B.Run"}}
	for in, want := range map[string]string{"Hooks": "S.Hooks", "HOOKS": "S.Hooks", "hooks": "S.Hooks.hooks"} {
		if got, err := Resolve(m, in); err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Resolve(m, "Run"); err == nil || !strings.Contains(err.Error(), "S.A.Run\n  S.B.Run") {
		t.Errorf("two units with one name is a question, not a guess: %v", err)
	}
}

func TestNames(t *testing.T) {
	m := load(t, "examples", "openclaw")
	for in, want := range map[string]string{
		"OpenClaw.Gateway.Access": "OpenClaw.Gateway.Access",
		"access":                  "OpenClaw.Gateway.Access",
		"[Gateway.Access]":        "OpenClaw.Gateway.Access",
		"approval-is-explicit":    "OpenClaw.Gateway.Access.approval-is-explicit",
	} {
		if got, err := Resolve(m, in); err != nil || got != want {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	if _, err := Resolve(m, "acces"); err == nil || !strings.Contains(err.Error(), "OpenClaw.Gateway.Access") {
		t.Errorf("a near miss should list names that contain it: %v", err)
	}
	if _, err := Resolve(m, "zzz"); err == nil || !strings.Contains(err.Error(), "sysdef agent tree") {
		t.Errorf("a miss should say where to look: %v", err)
	}
}

func TestFlow(t *testing.T) {
	m := load(t, "testdata", "kiosk")
	v := Look(m, "fsl")
	var b bytes.Buffer
	v.Flow(&b, "Kiosk.Till.purchase", 3)
	if want := `== FSL, the implementation ==
named by: no other behavior

Kiosk.Till.purchase
  Runs when a visitor pays.
  1. Place a hold on the card for the ticket price.
  2. Ask [Kiosk.Printer.print] for a ticket:
     => Kiosk.Printer.print
          Runs for each paid order.
          1. Check the paper level.
          2. Render the ticket.
          3. Report success or failure to [Kiosk.Till].
             =| Kiosk.Till: names the unit, not which behavior. It has: purchase
     a. if it succeeds, capture the hold and record a sale.
     b. if it fails, release the hold so the visitor is not charged.
  3. Show the result.

=> leads to another behavior (1). =| stops at a unit, because the text does not name a behavior (1).
`; b.String() != want {
		t.Errorf("flow:\n%s\nwant:\n%s", b.String(), want)
	}
	b.Reset()
	v.Flow(&b, "Kiosk.Till.purchase", 1)
	if s := b.String(); !strings.Contains(s, "=> Kiosk.Printer.print (not opened: --depth)") || strings.Contains(s, "paper level") {
		t.Errorf("depth 1 opened another behavior:\n%s", s)
	}
	b.Reset()
	v.Flow(&b, "Kiosk.Printer.print", 3)
	if s := b.String(); !strings.Contains(s, "named by: Kiosk.Till.purchase step 2\n") {
		t.Errorf("what names a behavior is missing:\n%s", s)
	}
}

func TestAFlowThatLoopsEnds(t *testing.T) {
	rec := func(text string) *model.Rec { return &model.Rec{Kind: "behavior", Text: text, Intro: &text} }
	sys := "S"
	unit := &model.Rec{Kind: "unit", Behavior: []string{"S.a", "S.b"}}
	m := &model.Model{Meta: model.Meta{System: "S"}, Order: []string{"S", "S.a", "S.b"}, Entities: map[string]*model.Entity{
		"S":   {FQN: "S", Name: "S", Kind: "unit", Layers: map[string]*model.Rec{"fsl": unit}},
		"S.a": {FQN: "S.a", Name: "a", Kind: "behavior", Owner: &sys, Layers: map[string]*model.Rec{"fsl": rec("Then [S.b].")}},
		"S.b": {FQN: "S.b", Name: "b", Kind: "behavior", Owner: &sys, Layers: map[string]*model.Rec{"fsl": rec("Then [S.a].")}},
	}, Refs: []model.Ref{{Src: "S.a", Layer: "fsl", Target: "S.b"}, {Src: "S.b", Layer: "fsl", Target: "S.a"}}}
	var b bytes.Buffer
	Look(m, "fsl").Flow(&b, "S.a", 99)
	if s := b.String(); strings.Count(s, "=> S.a (shown above)") != 1 {
		t.Errorf("a loop should be named once and stop:\n%s", s)
	}
}

func TestAFlowThatGoesNowhereSaysSo(t *testing.T) {
	m := load(t, "examples", "openclaw")
	v := Look(m, "fsl")
	for _, f := range m.Order {
		if m.Entities[f].Kind != "behavior" || m.Entities[f].Layers["fsl"] == nil {
			continue
		}
		var b bytes.Buffer
		v.Flow(&b, f, 3)
		s := b.String()
		arrows := strings.Contains(s, "=> OpenClaw") || strings.Contains(s, "=| OpenClaw")
		if nowhere := strings.Contains(s, "names no other behavior or unit"); nowhere == arrows {
			t.Errorf("%s: arrows %v, says it goes nowhere %v", f, arrows, nowhere)
		}
	}
}
