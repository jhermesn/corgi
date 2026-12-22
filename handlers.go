package main

import (
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const maxFormBytes = 16 << 10

//go:embed ui
var ui embed.FS

var adminPage = template.Must(template.ParseFS(ui, "ui/admin.html"))

// publicHandler only opens links: nothing on this port can change them. It also
// serves the icon, because phones fetch it without the login of the admin page.
func publicHandler(s *store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /icon.png", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, ui, "ui/icon.png")
	})
	mux.HandleFunc("GET /{slug}", func(w http.ResponseWriter, r *http.Request) {
		// Links expire and get deleted, so browsers must not remember them.
		w.Header().Set("Cache-Control", "no-store")
		l, found := s.get(r.PathValue("slug"))
		if !found {
			http.Error(w, "This link does not exist or has expired.", http.StatusNotFound)
			return
		}
		http.Redirect(w, r, l.Target, http.StatusFound)
	})
	return mux
}

type adminData struct {
	BaseURL, Slug, Target, Error string
	Links                        []link
}

func adminHandler(s *store, baseURL string, authenticate func(http.Handler) http.Handler) http.Handler {
	render := func(w http.ResponseWriter, status int, data adminData) {
		data.BaseURL, data.Links = baseURL, s.list()
		w.WriteHeader(status)
		if err := adminPage.Execute(w, data); err != nil {
			slog.Error("rendering the admin page", "error", err)
		}
	}

	mux := http.NewServeMux()
	mux.Handle("GET /ui/", http.FileServerFS(ui))
	mux.HandleFunc("GET /manifest.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		icon := map[string]string{"src": baseURL + "/icon.png", "sizes": "512x512", "type": "image/png"}
		if err := json.NewEncoder(w).Encode(map[string]any{
			"name": "Corgi", "start_url": "/", "display": "standalone", "icons": []any{icon},
			"background_color": "#16130f", "theme_color": "#16130f",
		}); err != nil {
			slog.Error("writing the manifest", "error", err)
		}
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		render(w, http.StatusOK, adminData{})
	})
	mux.HandleFunc("POST /{$}", func(w http.ResponseWriter, r *http.Request) {
		slug, target := strings.TrimSpace(r.PostFormValue("slug")), strings.TrimSpace(r.PostFormValue("target"))
		days, _ := strconv.Atoi(r.PostFormValue("days"))
		err := s.add(slug, target, time.Duration(days)*24*time.Hour)
		switch {
		case err == nil:
			http.Redirect(w, r, "/", http.StatusSeeOther)
		case errors.Is(err, errSlugTaken), errors.Is(err, errInvalidSlug), errors.Is(err, errInvalidTarget):
			render(w, http.StatusUnprocessableEntity, adminData{Slug: slug, Target: target, Error: err.Error()})
		default:
			fail(w, err)
		}
	})
	mux.HandleFunc("POST /delete/{slug}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.remove(r.PathValue("slug")); err != nil {
			fail(w, err)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	protected := authenticate(http.NewCrossOriginProtection().Handler(http.MaxBytesHandler(mux, maxFormBytes)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' "+baseURL+"; frame-ancestors 'none'; form-action 'self'")
		protected.ServeHTTP(w, r)
	})
}

func fail(w http.ResponseWriter, err error) {
	slog.Error("saving links", "error", err)
	http.Error(w, "The change was not saved. Check the server log.", http.StatusInternalServerError)
}

// requireToken accepts requests that carry a valid token from the login proxy. An
// empty header looks where Cloudflare Access and most other proxies put it.
func requireToken(verifier *oidc.IDTokenVerifier, header string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := r.Header.Get(header)
			if header == "" {
				token = cmp.Or(r.Header.Get("Cf-Access-Jwt-Assertion"), r.Header.Get("Authorization"))
			}
			if _, err := verifier.Verify(r.Context(), strings.TrimPrefix(token, "Bearer ")); err != nil {
				slog.Warn("admin request rejected", "error", err)
				http.Error(w, "Log in to manage links.", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
