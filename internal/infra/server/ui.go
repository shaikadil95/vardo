package server

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed static
var staticFiles embed.FS

// mountUI registers the embedded static file handler.
// Hash-based routing (#/sessions, #/sessions/:id) never reaches the server,
// so a plain FileServerFS on GET / is sufficient — it serves index.html for /
// and any static asset under /css/* and /js/*.
func (s *Server) mountUI(mux *http.ServeMux) {
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		// unreachable if go:embed directive is correct
		panic("ui: embedded static directory not found: " + err.Error())
	}
	mux.Handle("GET /", http.FileServerFS(sub))
}
