package maps

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func kioskCopy(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "testdata", "kiosk"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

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

// carried lists the files built into the binary that match a pattern.
func carried(t *testing.T, pattern string) []string {
	t.Helper()
	names, err := fs.Glob(web, "web/"+pattern)
	if err != nil {
		t.Fatal(err)
	}
	for i := range names {
		names[i] = strings.TrimPrefix(names[i], "web/")
	}
	sort.Strings(names)
	return names
}

func TestTheLauncherListsExactlyTheMapsTheBinaryCarries(t *testing.T) {
	srv := httptest.NewServer(Handler(kioskCopy(t)))
	defer srv.Close()
	code, hdr, page := get(t, srv, "/")
	if code != 200 || !strings.Contains(hdr.Get("Content-Type"), "text/html") {
		t.Fatalf("/: %d %s", code, hdr.Get("Content-Type"))
	}
	var listed []string
	for _, m := range regexp.MustCompile(`"(m\d\d-[a-z-]+\.html)"`).FindAllStringSubmatch(page, -1) {
		listed = append(listed, m[1])
	}
	sort.Strings(listed)
	have := carried(t, "m[0-9][0-9]-*.html")
	if len(have) < 20 {
		t.Fatalf("expected the binary to carry the maps, found %d", len(have))
	}
	if strings.Join(listed, " ") != strings.Join(have, " ") {
		t.Errorf("the launcher lists\n  %v\nbut the binary carries\n  %v", listed, have)
	}
}

// The tool runs with no network, so every page may only load files the binary carries.
func TestEveryPageLoadsOnlyFilesTheBinaryCarries(t *testing.T) {
	srv := httptest.NewServer(Handler(kioskCopy(t)))
	defer srv.Close()
	local := regexp.MustCompile(`(?:src|href)="([^"#?]+)`)
	remote := regexp.MustCompile(`https?://[^\s"'<>)]+`)
	for _, name := range append(carried(t, "*.html"), carried(t, "*.js")...) {
		code, _, body := get(t, srv, "/"+name)
		if code != 200 {
			t.Errorf("%s: %d", name, code)
			continue
		}
		for _, u := range remote.FindAllString(body, -1) {
			if !strings.HasPrefix(u, "http://www.w3.org/") { // XML namespaces are names, not requests
				t.Errorf("%s mentions %s: pages must not reach for the network", name, u)
			}
		}
		if !strings.HasSuffix(name, ".html") {
			continue
		}
		refs := local.FindAllStringSubmatch(body, -1)
		if len(refs) < 2 {
			t.Errorf("%s: expected it to load a script and a stylesheet, found %v", name, refs)
		}
		for _, r := range refs {
			if strings.Contains(r[1], "${") { // a link built in script
				continue
			}
			if code, _, _ := get(t, srv, "/"+r[1]); code != 200 {
				t.Errorf("%s loads %s: %d", name, r[1], code)
			}
		}
	}
}

func TestMapsReadTheSysdefAgainOnEveryLoad(t *testing.T) {
	root := kioskCopy(t)
	srv := httptest.NewServer(Handler(root))
	defer srv.Close()
	model := func() string {
		code, hdr, body := get(t, srv, "/model.json")
		if code != 200 || hdr.Get("Cache-Control") != "no-store" {
			t.Fatalf("model.json: %d, Cache-Control %q", code, hdr.Get("Cache-Control"))
		}
		return body
	}
	if !strings.Contains(model(), "A ticket kiosk.") {
		t.Fatal("model.json does not carry the kiosk's description")
	}
	file := filepath.Join(root, "hl", "Kiosk.yaml")
	raw, _ := os.ReadFile(file)
	if err := os.WriteFile(file, []byte(strings.Replace(string(raw), "A ticket kiosk.", "A kiosk that sells tickets.", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model(), "A kiosk that sells tickets.") {
		t.Error("an edit to the YAML did not show on the next load")
	}
	if code, _, _ := get(t, srv, "/hl/Kiosk.yaml"); code != 404 {
		t.Errorf("the sysdef's own files must not be served: %d", code)
	}
	if code, _, _ := get(t, srv, "/favicon.ico"); code != 204 {
		t.Errorf("favicon: %d", code)
	}
}

// SYSDEF_MAPS_DIR is for working on the pages: it serves them from a folder.
func TestPagesCanBeServedFromAFolderWhileDeveloping(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>from the folder"), 0o644)
	t.Setenv("SYSDEF_MAPS_DIR", dir)
	srv := httptest.NewServer(Handler(kioskCopy(t)))
	defer srv.Close()
	if _, _, body := get(t, srv, "/"); !strings.Contains(body, "from the folder") {
		t.Errorf("/ was not served from SYSDEF_MAPS_DIR: %q", body)
	}
	if code, _, _ := get(t, srv, "/model.json"); code != 200 {
		t.Errorf("model.json: %d", code)
	}
}
