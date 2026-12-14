package spine

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func get(t *testing.T, srv *httptest.Server, path string) (int, http.Header, string) {
	t.Helper()
	res, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, string(body)
}

func TestReaderServesThePageAndEverythingItLoads(t *testing.T) {
	srv := httptest.NewServer(Handler(kioskCopy(t)))
	defer srv.Close()
	code, hdr, page := get(t, srv, "/")
	if code != 200 || !strings.Contains(hdr.Get("Content-Type"), "text/html") {
		t.Fatalf("/: %d %s", code, hdr.Get("Content-Type"))
	}
	// The binary must carry every file the page asks for: it runs with no network.
	refs := regexp.MustCompile(`(?:src|href)="([^"#]+)"`).FindAllStringSubmatch(page, -1)
	if len(refs) < 2 {
		t.Fatalf("expected the page to load a script and a stylesheet, found %v", refs)
	}
	for _, r := range refs {
		if strings.Contains(r[1], "//") {
			t.Errorf("page loads %s from the network", r[1])
		} else if code, _, _ := get(t, srv, "/"+r[1]); code != 200 {
			t.Errorf("%s: %d", r[1], code)
		}
	}
	if code, _, _ := get(t, srv, "/favicon.ico"); code != 204 {
		t.Errorf("favicon: %d", code)
	}
	if code, _, _ := get(t, srv, "/hl/Kiosk.yaml"); code != 404 {
		t.Errorf("the sysdef's own files must not be served: %d", code)
	}
}

func TestReaderReadsTheSysdefAgainOnEveryLoad(t *testing.T) {
	root := kioskCopy(t)
	srv := httptest.NewServer(Handler(root))
	defer srv.Close()
	desc := func() string {
		code, hdr, body := get(t, srv, "/model.json")
		if code != 200 || hdr.Get("Cache-Control") != "no-store" {
			t.Fatalf("model.json: %d, Cache-Control %q", code, hdr.Get("Cache-Control"))
		}
		var m struct {
			Meta     struct{ System string }
			Entities map[string]struct {
				Layers map[string]struct{ Description string }
			}
		}
		if err := json.Unmarshal([]byte(body), &m); err != nil || m.Meta.System != "Kiosk" {
			t.Fatalf("model.json: %v", err)
		}
		return m.Entities["Kiosk.Ledger"].Layers["hl"].Description
	}
	if got := desc(); got != "Keeps the record of sales." {
		t.Fatalf("before the edit: %q", got)
	}
	p := filepath.Join(root, "hl", "Kiosk.yaml")
	raw, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(raw), "Keeps the record of sales.", "Keeps every sale forever.", 1)), 0o644)
	if got := desc(); got != "Keeps every sale forever." {
		t.Errorf("after the edit: %q", got)
	}
	// A YAML file broken mid-edit is an error the page can show, not a crash.
	os.WriteFile(p, []byte("system: Kiosk\ndescription: [unclosed\n"), 0o644)
	if code, _, body := get(t, srv, "/model.json"); code != 500 || !strings.Contains(body, "hl/Kiosk.yaml") {
		t.Errorf("broken YAML: %d %q", code, body)
	}
}

func TestReaderOnlyGetsLinksThatPassTheCheck(t *testing.T) {
	root := kioskCopy(t)
	srv := httptest.NewServer(Handler(root))
	defer srv.Close()
	links := func() string {
		code, _, body := get(t, srv, "/links.json")
		if code != 200 {
			t.Fatalf("links.json: %d %s", code, body)
		}
		return strings.TrimSpace(body)
	}

	if got := links(); got != "null" {
		t.Errorf("no file: %s", got)
	}
	writeLinks(t, root, `{"version":1,"generated_by":"test","items":[{"req":"Kiosk.charge_without_ticket","refined_by":[],"met_by":[
		{"fqn":"Kiosk.Till.purchase","step":"2b","quote":"release the hold so the visitor is not charged"},
		{"fqn":"Kiosk.Till.purchase","quote":"this sentence is not in the sysdef"}]}]}`)
	want := `{"version":1,"generated_by":"test","items":[{"req":"Kiosk.charge_without_ticket","refined_by":[],"met_by":[{"fqn":"Kiosk.Till.purchase","step":"2b","quote":"release the hold so the visitor is not charged"}]}]}`
	if got := links(); got != want {
		t.Errorf("one good link, one bad:\n got %s\nwant %s", got, want)
	}

	// Edit the step that was quoted: the link goes away by itself, with no regeneration.
	p := filepath.Join(root, "fsl", "Kiosk", "Till.yaml")
	raw, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(raw), "release the hold", "drop the hold", 1)), 0o644)
	if got := links(); got != "null" {
		t.Errorf("after the quoted text changed: %s", got)
	}

	for name, body := range map[string]string{"a file that is not JSON": "{", "a file with no items": `{"version":1,"items":[]}`} {
		writeLinks(t, root, body)
		if got := links(); got != "null" {
			t.Errorf("%s: %s", name, got)
		}
	}
}
