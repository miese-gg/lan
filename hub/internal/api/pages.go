package api

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	texttemplate "text/template"
	"time"

	"github.com/miese-gg/lan/hub/internal/store"
)

//go:embed pages
var pageFiles embed.FS

var pageTemplates = template.Must(template.New("").Funcs(template.FuncMap{"size": formatSize}).ParseFS(pageFiles, "pages/*.html"))

var installTemplate = texttemplate.Must(texttemplate.ParseFS(pageFiles, "pages/install.sh"))

// page is what the web pages show. Overview, Free, and Code are only set on the kiosk screen.
type page struct {
	Address string
	URL     string
	Hub     string // the hub's own version
	// Client holds the app by system, and Version its version.
	Client   map[string]store.ClientFile
	Version  string
	Code     string
	Overview store.Overview
	Free     string
	// Problem tells that the hub has a problem, instead of the link.
	Problem bool
}

// startPage is public and tells nothing about members or games.
func (s *server) startPage(w http.ResponseWriter, r *http.Request) {
	shown, err := s.joinPage(r.Context())
	if err != nil {
		s.unavailable(w, r, "hub_unavailable", err)
		return
	}
	s.writePage(w, http.StatusOK, "start.html", shown)
}

// joinPage is what both pages say about joining.
func (s *server) joinPage(ctx context.Context) (page, error) {
	client, err := s.store.Client(ctx)
	shown := page{Address: s.shortAddress(), URL: s.config.PublicURL, Hub: s.version, Client: client}
	for _, file := range client {
		shown.Version = file.Version
	}
	return shown, err
}

// downloadClient is public, because people need the app before they can have an account.
func (s *server) downloadClient(w http.ResponseWriter, r *http.Request) {
	system := r.PathValue("system")
	files, err := s.store.Client(r.Context())
	if err != nil {
		s.unavailable(w, r, "artifact_unavailable", err)
		return
	}
	client, exists := files[system]
	types := map[string]string{"zip": "application/zip", "tar.gz": "application/gzip"}
	if !exists || types[client.Format] == "" {
		s.writeError(w, http.StatusNotFound, "not_found")
		return
	}
	_, file, err := s.store.OpenArtifact(r.Context(), client.SHA256)
	if err != nil {
		s.unavailable(w, r, "artifact_unavailable", err)
		return
	}
	defer file.Close()
	header := w.Header()
	header.Set("Content-Type", types[client.Format])
	header.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="miesegg-%s-%s.%s"`, client.Version, system, client.Format))
	header.Set("ETag", `"`+client.SHA256+`"`)
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, file)
}

// installScript installs the macOS app. macOS blocks unsigned apps that a browser downloaded, but
// not those that a script loads.
func (s *server) installScript(w http.ResponseWriter, r *http.Request) {
	files, err := s.store.Client(r.Context())
	if err != nil {
		s.unavailable(w, r, "artifact_unavailable", err)
		return
	}
	client, exists := files["macos"]
	if !exists || client.Format != "tar.gz" {
		s.writeError(w, http.StatusNotFound, "not_found")
		return
	}
	var script bytes.Buffer
	if err := installTemplate.Execute(&script, map[string]string{"URL": s.config.PublicURL, "Version": client.Version, "SHA256": client.SHA256}); err != nil {
		s.unavailable(w, r, "artifact_unavailable", err)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/plain; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	if _, err := script.WriteTo(w); err != nil {
		s.log.Debug("script not delivered", "error", err)
	}
}

// kioskPage is for a screen that everyone in the room can see. Its link contains a secret,
// because the page shows an invite code. Nothing can be changed there.
func (s *server) kioskPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	valid, err := s.store.IsKioskKey(ctx, r.URL.Query().Get("key"))
	if err == nil && !valid {
		s.writePage(w, http.StatusForbidden, "kiosk-refused.html", page{})
		return
	}
	var shown page
	if err == nil {
		shown, err = s.joinPage(ctx)
	}
	var invite store.Invite
	if err == nil {
		fresh := store.NewInvite{ID: NewID("invite"), Code: NewInviteCode(), Role: "member", Lifetime: DefaultInviteLifetime}
		invite, err = s.store.KioskInvite(ctx, fresh, s.now())
	}
	if err == nil {
		shown.Code = invite.Code
		shown.Overview, err = s.store.Overview(ctx)
	}
	if err == nil {
		shown.Free = formatSize(shown.Overview.FreeSpace)
	}
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("request failed", "path", r.URL.Path, "error", err)
			s.writePage(w, http.StatusServiceUnavailable, "kiosk-refused.html", page{Problem: true})
		}
		return
	}
	s.writePage(w, http.StatusOK, "kiosk.html", shown)
}

// shortAddress is what people type into the app.
func (s *server) shortAddress() string { return strings.TrimPrefix(s.config.PublicURL, "http://") }

func (s *server) writePage(w http.ResponseWriter, status int, name string, content page) {
	var out bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&out, name, content); err != nil {
		s.log.Error("page failed", "page", name, "error", err)
		status = http.StatusInternalServerError
		out.Reset()
	}
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer") // The kiosk link is secret.
	header.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	if _, err := out.WriteTo(w); err != nil {
		s.log.Debug("page not delivered", "error", err)
	}
}

func (s *server) getAsset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFileFS(w, r, pageFiles, "pages/assets/"+r.PathValue("file"))
}

func formatSize(bytes int64) string {
	if bytes >= 1e12 {
		return fmt.Sprintf("%.1f TB", float64(bytes)/1e12)
	}
	if bytes >= 1e9 {
		return fmt.Sprintf("%d GB", bytes/1e9)
	}
	return fmt.Sprintf("%d MB", max(1, bytes/1e6))
}
