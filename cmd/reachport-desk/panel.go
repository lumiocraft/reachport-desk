package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

//go:embed assets/*
var panelFS embed.FS

// Panel is the program's window: a small page served on the loopback interface,
// opened in the default browser. Loopback only, one random port, one session
// token in the URL that becomes an HttpOnly cookie. Nothing on the network can
// reach it, and a page on another site cannot drive it.
type Panel struct {
	desk  *Desk
	token string
	ln    net.Listener
	srv   *http.Server
}

func NewPanel(d *Desk) (*Panel, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	p := &Panel{desk: d, token: hex.EncodeToString(b[:])}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p.ln = ln
	mux := http.NewServeMux()
	mux.HandleFunc("/", p.handleIndex)
	mux.HandleFunc("/assets/", p.handleAsset)
	mux.HandleFunc("/api/state", p.guard(p.handleState))
	mux.HandleFunc("/api/apps", p.guard(p.handleApps))
	mux.HandleFunc("/api/do", p.guard(p.handleDo))
	mux.HandleFunc("/api/settings", p.guard(p.handleSettings))
	mux.HandleFunc("/api/token", p.guard(p.handleToken))
	mux.HandleFunc("/api/screenshot.jpg", p.guard(p.handleScreenshot))
	p.srv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	go func() {
		_ = p.srv.Serve(ln)
	}()
	return p, nil
}

// URL is the address to open. The token rides in the query once, then lives in
// a cookie, so it does not sit in the address bar or in browser history.
func (p *Panel) URL() string {
	return "http://" + p.ln.Addr().String() + "/?k=" + p.token
}

func (p *Panel) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return p.srv.Shutdown(ctx)
}

// authed reports whether the request carries the session cookie.
func (p *Panel) authed(r *http.Request) bool {
	c, err := r.Cookie("rd_session")
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(p.token)) == 1
}

func (p *Panel) guard(h func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !p.authed(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "This panel session expired. Open Reachport Desk again from the Start menu or the program folder."})
			return
		}
		if r.Method == http.MethodPost {
			// A cross-site form post cannot set this header without a preflight.
			if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Expected JSON."})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	}
}

func (p *Panel) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if k := r.URL.Query().Get("k"); k != "" && subtle.ConstantTimeCompare([]byte(k), []byte(p.token)) == 1 {
		http.SetCookie(w, &http.Cookie{
			Name:     "rd_session",
			Value:    p.token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if !p.authed(r) {
		// No session yet: show a short page that explains how to open the panel.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, expiredPage)
		return
	}
	page, err := panelFS.ReadFile("assets/panel.html")
	if err != nil {
		http.Error(w, "panel assets missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(page)
}

func (p *Panel) handleAsset(w http.ResponseWriter, r *http.Request) {
	if !p.authed(r) {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	sub, err := fs.Sub(panelFS, ".")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := sub.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	switch {
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, name, time.Time{}, f.(io.ReadSeeker))
}

func (p *Panel) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, p.desk.Snapshot())
}

func (p *Panel) handleApps(w http.ResponseWriter, r *http.Request) {
	apps, err := p.desk.Apps()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"apps": []App{}, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

func (p *Panel) handleDo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action string `json:"action"`
		Arg    string `json:"arg"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not read the request."})
		return
	}
	// The panel's close button sends "close:<pid>".
	if pid, ok := strings.CutPrefix(body.Action, "close:"); ok {
		n, err := strconv.Atoi(pid)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Bad process id."})
			return
		}
		msg, err := p.desk.Do(r.Context(), "close", strconv.Itoa(n))
		respond(w, msg, err)
		return
	}
	if br, ok := strings.CutPrefix(body.Action, "bright:"); ok {
		msg, err := p.desk.Do(r.Context(), "bright", br)
		respond(w, msg, err)
		return
	}
	msg, err := p.desk.Do(r.Context(), body.Action, body.Arg)
	respond(w, msg, err)
}

func respond(w http.ResponseWriter, msg string, err error) {
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

func (p *Panel) handleSettings(w http.ResponseWriter, r *http.Request) {
	var s Settings
	if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not read the settings."})
		return
	}
	if err := p.desk.SaveSettings(s); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Saved."})
}

func (p *Panel) handleToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not read the request."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := p.desk.SetToken(ctx, body.Token); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Connected."})
}

func (p *Panel) handleScreenshot(w http.ResponseWriter, r *http.Request) {
	img, err := p.desk.Screenshot()
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(img)))
	w.Write(img)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

var errNoPanel = errors.New("panel is not running")

const expiredPage = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Reachport Desk</title>
<style>
:root{color-scheme:light dark}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f3ef;color:#17181a;
font:14px/1.55 "Segoe UI Variable Text","Segoe UI",system-ui,sans-serif}
@media (prefers-color-scheme:dark){body{background:#131416;color:#eceae4}}
main{max-width:440px;padding:32px;border:1px solid rgba(128,128,128,.28);border-radius:14px;background:rgba(128,128,128,.05)}
h1{margin:0 0 8px;font-size:18px;letter-spacing:-.01em}
p{margin:0 0 10px;color:#6d6e69}
@media (prefers-color-scheme:dark){p{color:#9b9c96}}
code{font-family:"Cascadia Mono",ui-monospace,Consolas,monospace;font-size:.92em}
</style></head><body><main>
<h1>Open the panel from the program</h1>
<p>This page only answers a session that Reachport Desk started. Open the panel again by double-clicking <code>ReachportDesk.exe</code>, or from the shortcut in the Start menu.</p>
<p>If you just closed it, that is expected: the link stops working when the program stops.</p>
</main></body></html>`
