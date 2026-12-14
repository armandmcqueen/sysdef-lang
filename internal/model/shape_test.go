package model

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

const kiosk = "../../testdata/kiosk"

func loadKiosk(t *testing.T) *Model {
	t.Helper()
	m, err := Load(filepath.FromSlash(kiosk))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Meta.Problems) != 0 {
		t.Fatalf("fixture has problems: %v", m.Meta.Problems)
	}
	return m
}

// The model of the kiosk fixture, value by value. Everything the tools show
// comes from these fields, so each construct of the language is pinned here once.
func TestModelOfTheFixture(t *testing.T) {
	m := loadKiosk(t)

	t.Run("counts", func(t *testing.T) {
		got := m.Meta
		if got.System != "Kiosk" || got.Files != 4 || got.Names != 17 || got.References != 10 {
			t.Errorf("got %s, %d files, %d names, %d references", got.System, got.Files, got.Names, got.References)
		}
		wantKinds := map[string]map[string]int{
			"hl":  {"unit": 5, "actor": 2, "must": 2, "must_not": 1, "data": 1},
			"fsl": {"unit": 3, "must": 1, "must_not": 1, "behavior": 2, "data": 1, "config": 1},
		}
		if !reflect.DeepEqual(got.Kinds, wantKinds) {
			t.Errorf("kinds: %v", got.Kinds)
		}
	})

	// Files are read layer by layer, a folder before the file of the same name, and
	// names are listed as they are met. Tools print lists in this order.
	t.Run("names are in the order they are read", func(t *testing.T) {
		want := []string{
			"Kiosk.Till", "Kiosk.Till.refund_on_failure",
			"Kiosk", "Kiosk.Visitor", "Kiosk.Auditor",
			"Kiosk.ticket_for_every_payment", "Kiosk.charge_without_ticket", "Kiosk.sale",
			"Kiosk.Printer", "Kiosk.Ledger", "Kiosk.PaperVendor",
			"Kiosk.Till.hold_before_capture", "Kiosk.Till.capture_twice", "Kiosk.Till.sale",
			"Kiosk.Till.purchase", "Kiosk.Till.hold_timeout", "Kiosk.Printer.print",
		}
		if !reflect.DeepEqual(m.Order, want) {
			t.Errorf("order:\n got %v\nwant %v", m.Order, want)
		}
	})

	t.Run("a unit in both layers is one entity with two records", func(t *testing.T) {
		till := m.Entities["Kiosk.Till"]
		if till.Kind != "unit" || *till.Owner != "Kiosk" || till.Name != "Till" {
			t.Errorf("till: %+v", till)
		}
		hl, fsl := till.Layers["hl"], till.Layers["fsl"]
		if hl.File != "hl/Kiosk/Till.yaml" || fsl.File != "fsl/Kiosk/Till.yaml" || hl.Line != 1 {
			t.Errorf("files: %s:%d, %s", hl.File, hl.Line, fsl.File)
		}
		if !reflect.DeepEqual(hl.Must, []string{"Kiosk.Till.refund_on_failure"}) || len(hl.Behavior) != 0 {
			t.Errorf("hl entries: must %v behavior %v", hl.Must, hl.Behavior)
		}
		if !reflect.DeepEqual(fsl.Must, []string{"Kiosk.Till.hold_before_capture"}) ||
			!reflect.DeepEqual(fsl.MustNot, []string{"Kiosk.Till.capture_twice"}) ||
			!reflect.DeepEqual(fsl.Behavior, []string{"Kiosk.Till.purchase"}) ||
			!reflect.DeepEqual(fsl.Config, []string{"Kiosk.Till.hold_timeout"}) {
			t.Errorf("fsl entries: %+v", fsl)
		}
	})

	t.Run("an inline component, and one only in the HL", func(t *testing.T) {
		pr := m.Entities["Kiosk.Printer"].Layers
		if pr["hl"].File != "hl/Kiosk.yaml" || pr["hl"].Line != 11 || *pr["hl"].Description != "Prints tickets." {
			t.Errorf("printer hl: %s:%d %q", pr["hl"].File, pr["hl"].Line, *pr["hl"].Description)
		}
		if pr["fsl"] == nil || pr["fsl"].File != "fsl/Kiosk.yaml" {
			t.Errorf("printer fsl: %+v", pr["fsl"])
		}
		if l := m.Entities["Kiosk.Ledger"].Layers; l["hl"] == nil || l["fsl"] != nil {
			t.Errorf("ledger layers: %v", l)
		}
		if *pr["hl"].External || !*m.Entities["Kiosk.PaperVendor"].Layers["hl"].External {
			t.Error("external flag")
		}
		root := m.Entities["Kiosk"].Layers["hl"]
		if !reflect.DeepEqual(root.Components, []string{"Kiosk.Till", "Kiosk.Printer", "Kiosk.Ledger", "Kiosk.PaperVendor"}) {
			t.Errorf("components: %v", root.Components)
		}
	})

	t.Run("both forms of actor", func(t *testing.T) {
		v, a := m.Entities["Kiosk.Visitor"].Layers["hl"], m.Entities["Kiosk.Auditor"].Layers["hl"]
		if v.Kind != "actor" || *v.Description != "A person buying a ticket." || len(v.ConnectsTo) != 0 {
			t.Errorf("visitor: %+v", v)
		}
		want := []Conn{{Target: "Kiosk.Ledger", Text: "Reads the record of every sale."}}
		if *a.Description != "Reviews the sales record." || !reflect.DeepEqual(a.ConnectsTo, want) {
			t.Errorf("auditor: %q %v", *a.Description, a.ConnectsTo)
		}
	})

	t.Run("an entry with the same short name in two units, and in two layers", func(t *testing.T) {
		if m.Entities["Kiosk.sale"].Layers["hl"].Text != "One completed purchase." || m.Entities["Kiosk.sale"].Layers["fsl"] != nil {
			t.Errorf("Kiosk.sale: %+v", m.Entities["Kiosk.sale"].Layers)
		}
		if m.Entities["Kiosk.Till.sale"].Layers["fsl"] == nil || m.Entities["Kiosk.Till.sale"].Layers["hl"] != nil {
			t.Errorf("Kiosk.Till.sale: %+v", m.Entities["Kiosk.Till.sale"].Layers)
		}
	})

	t.Run("a data entry keeps its fields in order, each in one normal form", func(t *testing.T) {
		got, _ := json.Marshal(m.Entities["Kiosk.Till.sale"].Layers["fsl"].Entry)
		want := `{"description":"One completed purchase.","fields":{"amount":{"description":"Price in cents.","type":"integer"},"ticket":{"description":"The printed ticket number."}}}`
		if string(got) != want {
			t.Errorf("entry:\n got %s\nwant %s", got, want)
		}
		got, _ = json.Marshal(m.Entities["Kiosk.Till.hold_timeout"].Layers["fsl"].Entry)
		want = `{"description":"How long a card hold is kept while waiting for the [Kiosk.Printer].","type":"duration","default":"30s"}`
		if string(got) != want {
			t.Errorf("config entry:\n got %s\nwant %s", got, want)
		}
	})

	t.Run("a behavior is an intro and numbered steps", func(t *testing.T) {
		b := m.Entities["Kiosk.Till.purchase"].Layers["fsl"]
		if *b.Intro != "Runs when a visitor pays." || len(b.Steps) != 3 {
			t.Fatalf("intro %q, %d steps", *b.Intro, len(b.Steps))
		}
		want := []SubStep{
			{N: "a", Text: "if it succeeds, capture the hold and record a sale."},
			{N: "b", Text: "if it fails, release the hold so the visitor is not charged."},
		}
		if b.Steps[1].N != "2" || b.Steps[1].Text != "Ask [Kiosk.Printer.print] for a ticket:" || !reflect.DeepEqual(b.Steps[1].Sub, want) {
			t.Errorf("step 2: %+v", b.Steps[1])
		}
	})

	t.Run("references say where they were written", func(t *testing.T) {
		type where struct{ src, layer, target, via, field, step, path string }
		var got []where
		for _, r := range m.Refs {
			got = append(got, where{r.Src, r.Layer, r.Target, r.Via, r.Field, r.Step, r.Path})
		}
		want := []where{
			{"Kiosk", "hl", "Kiosk.Visitor", "prose", "description", "", ""},
			{"Kiosk", "hl", "Kiosk.Printer", "prose", "description", "", ""},
			{"Kiosk.Auditor", "hl", "Kiosk.Ledger", "connects_to", "connects_to", "", ""},
			{"Kiosk.Printer", "hl", "Kiosk.PaperVendor", "connects_to", "connects_to", "", ""},
			{"Kiosk.Till", "hl", "Kiosk.Printer", "connects_to", "connects_to", "", ""},
			{"Kiosk.Till", "hl", "Kiosk.Printer", "prose", "description", "", ""},
			{"Kiosk.Printer.print", "fsl", "Kiosk.Till", "prose", "behavior", "3", ""},
			{"Kiosk.Till", "fsl", "Kiosk.Till.sale", "prose", "description", "", ""},
			{"Kiosk.Till.hold_timeout", "fsl", "Kiosk.Printer", "prose", "config", "", "description"},
			{"Kiosk.Till.purchase", "fsl", "Kiosk.Printer.print", "prose", "behavior", "2", ""},
		}
		for _, l := range [][]where{got, want} {
			sort.Slice(l, func(i, j int) bool { return fmt.Sprint(l[i]) < fmt.Sprint(l[j]) })
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("refs:\n got %v\nwant %v", got, want)
		}
	})

	t.Run("the source hash changes only when the YAML does", func(t *testing.T) {
		again := loadKiosk(t)
		if m.Meta.SourceHash != again.Meta.SourceHash || len(m.Meta.SourceHash) != 16 {
			t.Errorf("hash %q then %q", m.Meta.SourceHash, again.Meta.SourceHash)
		}
	})
}
