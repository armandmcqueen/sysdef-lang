// Package spine is one way to read a sysdef: the HL as a single document, each
// part opening the FSL unit of the same name in place.
package spine

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

//go:embed web
var web embed.FS

// Handler serves the reader for the sysdef at root. The model and the links are
// built again on every request, so an edit to the YAML shows on refresh.
func Handler(root string) http.Handler {
	static, _ := fs.Sub(web, "web")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(static)))
	mux.HandleFunc("/model.json", func(w http.ResponseWriter, r *http.Request) {
		m, err := model.Load(root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(m)
	})
	// Links an agent read from the text. Checked on every load, so only a link whose
	// quote is in the sysdef as it is now reaches the page.
	mux.HandleFunc("/links.json", func(w http.ResponseWriter, r *http.Request) {
		m, err := model.Load(root)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		l, err := servedLinks(root, m)
		if err != nil {
			fmt.Fprintln(os.Stderr, "sysdef: ignoring links:", err)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(l)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// Serve runs the reader on a local port and blocks until the server stops.
func Serve(root string, port int, open bool) error {
	return ServeHandler(Handler(root), root, port, open)
}

// ServeHandler serves any view of the sysdef at root on a local port: it checks
// that the sysdef loads, prints the address, optionally opens the browser, and
// blocks until the server stops.
func ServeHandler(h http.Handler, root string, port int, open bool) error {
	if _, err := model.Load(root); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://localhost:%d/", ln.Addr().(*net.TCPAddr).Port)
	fmt.Println(url)
	if open {
		openBrowser(url)
	}
	return http.Serve(ln, h)
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", url).Start()
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		exec.Command("xdg-open", url).Start()
	}
}
