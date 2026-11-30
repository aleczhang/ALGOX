// Package gui serves algox's page: in the desktop window (app.go), in a
// browser through the app's Browser access (apppage.go), and from
// `algox web` (web.go). All three use Handler.
package gui

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"sync"

	"algox/internal/catalog"
	"algox/internal/settings"
)

//go:embed assets
var embedded embed.FS

// Assets are the page's files, assets/ at their root.
func Assets() fs.FS {
	sub, _ := fs.Sub(embedded, "assets")
	return sub
}

// Handler serves the page's files and its JSON API.
type Handler struct {
	Version string
	// Web is true when the page is in a browser, not the app's own window.
	Web bool
	// Page is the app's Browser access; nil where there is none (`algox web`).
	// Its routes are on the app's window only, so a browser can neither read
	// the key nor turn the page off under itself.
	Page *AppPage
	// Data is algox.db, or why it couldn't be opened.
	Data Data
	// OpenURL hands an address to the user's browser. The desktop app sets it
	// to Wails' browser; it is nil in a browser and in `algox web`, where the
	// page opens its own links.
	OpenURL func(url string) error
	// Catalog, when set, replaces the real catalogue the plan reads from
	// (tests, which must not use the network).
	Catalog *catalog.Resolver

	mux  *http.ServeMux
	plan sync.Once // the catalogue resolver, made when the plan first asks
	cat  *catalog.Resolver
}

// NewHandler builds the routes.
func NewHandler(version string, web bool, page *AppPage, data Data) *Handler {
	h := &Handler{Version: version, Web: web, Page: page, Data: data, mux: http.NewServeMux()}
	// The sync reads a catalogue the plan also reads: one copy, one pace.
	if h.Data.Sync != nil {
		h.Data.Sync.Catalog = h.resolver()
	}
	h.mux.HandleFunc("GET /api/state", h.state)
	h.mux.HandleFunc("POST /api/settings", h.saveSettings)
	h.dataRoutes()
	if !web {
		h.mux.HandleFunc("POST /api/open-url", h.openURL)
	}
	if !web && page != nil {
		h.mux.HandleFunc("GET /api/web-page", h.webPage)
		h.mux.HandleFunc("POST /api/web-page", h.setWebPage)
	}
	h.mux.Handle("GET /", noStore(http.FileServerFS(Assets())))
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.mux.ServeHTTP(w, r) }

type stateJSON struct {
	Version  string            `json:"version"`
	Web      bool              `json:"web"`
	Settings settings.Settings `json:"settings"`
	// Problem says why settings.json couldn't be read, when it couldn't.
	Problem string `json:"problem,omitempty"`
	// DataProblem says why algox.db couldn't be opened, when it couldn't.
	DataProblem string `json:"dataProblem,omitempty"`
}

func (h *Handler) stateNow() stateJSON {
	s, err := settings.Load()
	st := stateJSON{Version: h.Version, Web: h.Web, Settings: s, DataProblem: h.Data.Problem}
	if err != nil {
		st.Problem = err.Error()
	}
	return st
}

func (h *Handler) state(w http.ResponseWriter, _ *http.Request) { writeJSON(w, h.stateNow()) }

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var s settings.Settings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&s); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := settings.Save(s); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The review queue follows the floor: problems at or below it leave now,
	// ones above it join.
	if h.Data.Store != nil {
		if err := h.Data.Store.SetReviewFloor(s.ReviewFloor); err != nil {
			http.Error(w, "saved, but the review queue could not be updated: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, h.stateNow())
}

func (h *Handler) webPage(w http.ResponseWriter, _ *http.Request) { writeJSON(w, h.Page.Status()) }

func (h *Handler) setWebPage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode   Mode `json:"mode"`
		Port   int  `json:"port"`
		NewKey bool `json:"newKey"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.Page.Apply(req.Mode, req.Port, req.NewKey); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, h.Page.Status())
}

// openURL opens an address in the user's own browser. The app's window is a
// WebKit view with no browser in it: a link that asks for a new window has none
// to open and does nothing at all, and a plain one would replace ALGOX with the
// site. So the page sends the address here, and the site opens where the user
// keeps their tabs. A browser opens the link itself and has no such route.
func (h *Handler) openURL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<13)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	u, err := url.Parse(req.URL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		http.Error(w, "url: an http or https address", http.StatusBadRequest)
		return
	}
	if h.OpenURL == nil {
		http.Error(w, "opening addresses is not available here", http.StatusNotImplemented)
		return
	}
	if err := h.OpenURL(u.String()); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, struct{}{})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// noStore keeps a browser from serving an old script after an update.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}
