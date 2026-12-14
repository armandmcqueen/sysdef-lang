// Package maps is a set of pictures of a sysdef's structure: which unit owns
// which, and how the units connect. Each picture is one page and shows one layer
// at a time, the intent (HL) or the implementation (FSL), never a blend.
//
// The neighbourhood view and the ownership tree are the dependable ones. The rest
// are experiments, kept so that a reader can find out which of them help.
package maps

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"

	"github.com/armandmcqueen/sysdef-lang/internal/model"
)

//go:embed web
var web embed.FS

// Handler serves the maps for the sysdef at root. The model is built again on
// every request, so an edit to the YAML shows on refresh.
//
// When developing the pages, SYSDEF_MAPS_DIR names a folder to serve them from
// in place of the copies built into the binary, so an edit needs no rebuild.
func Handler(root string) http.Handler {
	var static fs.FS
	if dir := os.Getenv("SYSDEF_MAPS_DIR"); dir != "" {
		static = os.DirFS(dir)
	} else {
		static, _ = fs.Sub(web, "web")
	}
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
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}
