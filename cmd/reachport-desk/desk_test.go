package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	owner = int64(111)
	token = "123456789:AAEsecretsecretsecretsecret12345"
)

// ---- fake Telegram ----

type fakeTG struct {
	mu    sync.Mutex
	calls []string // "method|body"
	srv   *httptest.Server
}

func newFakeTG() *fakeTG {
	f := &fakeTG{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		f.mu.Lock()
		f.calls = append(f.calls, method+"|"+string(body))
		f.mu.Unlock()
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}))
	return f
}

func (f *fakeTG) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "sendMessage|") {
			var m struct {
				Text string `json:"text"`
			}
			json.Unmarshal([]byte(strings.TrimPrefix(c, "sendMessage|")), &m)
			out = append(out, m.Text)
		}
	}
	return out
}

func (f *fakeTG) lastKeyboard() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if strings.HasPrefix(f.calls[i], "sendMessage|") {
			var m struct {
				RM struct {
					K [][]Button `json:"inline_keyboard"`
				} `json:"reply_markup"`
			}
			json.Unmarshal([]byte(strings.TrimPrefix(f.calls[i], "sendMessage|")), &m)
			var d []string
			for _, row := range m.RM.K {
				for _, b := range row {
					d = append(d, b.Data)
				}
			}
			return d
		}
	}
	return nil
}

func (f *fakeTG) methods() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		out = append(out, strings.SplitN(c, "|", 2)[0])
	}
	return out
}

// ---- fake computer ----

type fakePlat struct {
	mu      sync.Mutex
	apps    []App
	acted   []string
	shut    bool
	restart bool
	aborted bool
	bright  int
	never   []string
}

func newFakePlat() *fakePlat {
	return &fakePlat{apps: []App{{PID: 1, Name: "chrome", Title: "Inbox"}, {PID: 2, Name: "Code", Title: "main.go"}}, bright: 50}
}

func (p *fakePlat) record(s string) { p.mu.Lock(); p.acted = append(p.acted, s); p.mu.Unlock() }
func (p *fakePlat) did(s string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.acted {
		if a == s {
			return true
		}
	}
	return false
}
func (p *fakePlat) SetNeverClose(n []string) { p.never = n }
func (p *fakePlat) Lock() error              { p.record("lock"); return nil }
func (p *fakePlat) Sleep() error             { p.record("sleep"); return nil }
func (p *fakePlat) Hibernate() error         { p.record("hibernate"); return nil }
func (p *fakePlat) ShutdownNow(restart bool, delay int) error {
	p.mu.Lock()
	p.shut, p.restart = true, restart
	p.mu.Unlock()
	p.record("shutdown")
	return nil
}
func (p *fakePlat) AbortShutdown() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.shut {
		return ErrNoShutdown
	}
	p.aborted = true
	p.acted = append(p.acted, "abort")
	return nil
}
func (p *fakePlat) Screenshot() ([]byte, error) { p.record("screenshot"); return []byte("jpeg"), nil }
func (p *fakePlat) Volume(dir string, steps int) error {
	p.record("vol:" + dir)
	return nil
}
func (p *fakePlat) Media(k string) error { p.record("media:" + k); return nil }
func (p *fakePlat) Metrics() Metrics {
	return Metrics{Host: "TEST-PC", BatteryPct: 87, PluggedIn: true, CPUPct: 12, RAMUsedGB: 6, RAMTotalGB: 16, DiskFreeGB: 100, DiskTotalGB: 500, UptimeSec: 3600, Brightness: p.bright}
}
func (p *fakePlat) ListApps() ([]App, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]App, len(p.apps))
	copy(out, p.apps)
	return out, nil
}
func (p *fakePlat) CloseApp(pid int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, a := range p.apps {
		if a.PID == pid {
			p.apps = append(p.apps[:i], p.apps[i+1:]...)
			p.acted = append(p.acted, fmt.Sprintf("close:%d", pid))
			return nil
		}
	}
	return nil
}
func (p *fakePlat) KillApp(pid int) error { p.record(fmt.Sprintf("kill:%d", pid)); return nil }
func (p *fakePlat) OpenApp(name string) error {
	p.record("open:" + name)
	return nil
}
func (p *fakePlat) Brightness() (int, error) { return p.bright, nil }
func (p *fakePlat) SetBrightness(pct int) error {
	p.bright = pct
	p.record(fmt.Sprintf("bright:%d", pct))
	return nil
}

// ---- helpers ----

func newTestBot(t *testing.T, p Platform, tg *fakeTG, cfg Config) *Bot {
	t.Helper()
	b := NewBot(cfg, NewTelegram(tg.srv.URL, cfg.Token), p, log.New(io.Discard, "", 0))
	b.poll = 5 * time.Millisecond
	b.closeTimeout = 40 * time.Millisecond
	b.forceGrace = 5 * time.Millisecond
	return b
}

func msg(from int64, text string) Update {
	return Update{Message: &Message{From: &User{ID: from}, Chat: Chat{ID: from, Type: "private"}, Date: time.Now().Unix(), Text: text}}
}

func press(from int64, data string) Update {
	return Update{CallbackQuery: &CallbackQuery{ID: "cb", From: User{ID: from}, Message: &Message{Chat: Chat{ID: from, Type: "private"}}, Data: data}}
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

// ---- authorization ----

func TestStrangerIsIgnoredCompletely(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.HandleUpdate(context.Background(), msg(999, "/lock"))
	if len(tg.sent()) != 0 || len(p.acted) != 0 {
		t.Fatalf("a stranger caused %v / %v", tg.sent(), p.acted)
	}
}

func TestUnpairedBotNeverTouchesTheComputer(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, CloseTimeoutSeconds: 30})
	for _, text := range []string{"/lock", "/shutdown", "/status", "hello"} {
		b.HandleUpdate(context.Background(), msg(owner, text))
	}
	if len(p.acted) != 0 {
		t.Fatalf("unpaired bot acted: %v", p.acted)
	}
}

func TestPairingNeedsTheCodeFromThePanel(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, CloseTimeoutSeconds: 30})
	var paired int64
	b.onPair = func(id int64) { paired = id }

	b.HandleUpdate(context.Background(), msg(owner, "/start"))
	code, left := b.PairCode()
	if code == "" || left <= 0 {
		t.Fatal("no pairing code was shown")
	}
	b.HandleUpdate(context.Background(), msg(owner, "000000"))
	if paired != 0 {
		t.Fatal("a wrong code paired the account")
	}
	b.HandleUpdate(context.Background(), msg(owner, code))
	if paired != owner {
		t.Fatalf("right code did not pair, got %d", paired)
	}
}

func TestStaleMessageIsIgnored(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	old := Update{Message: &Message{From: &User{ID: owner}, Chat: Chat{ID: owner, Type: "private"}, Date: time.Now().Add(-10 * time.Minute).Unix(), Text: "/lock"}}
	b.HandleUpdate(context.Background(), old)
	if p.did("lock") {
		t.Fatal("a command that sat in the queue for 10 minutes still ran")
	}
}

// ---- actions ----

func TestShutdownNeedsAConfirmation(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.HandleUpdate(context.Background(), msg(owner, "/shutdown"))
	if p.did("shutdown") {
		t.Fatal("shut down without confirmation")
	}
	var yes string
	for _, d := range tg.lastKeyboard() {
		if strings.HasPrefix(d, "yes:shutdown:") {
			yes = d
		}
	}
	if yes == "" {
		t.Fatalf("no confirm button, keyboard %v", tg.lastKeyboard())
	}
	b.HandleUpdate(context.Background(), press(owner, yes))
	waitFor(t, time.Second, func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.shut })
}

func TestExpiredConfirmationIsRejected(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.HandleUpdate(context.Background(), press(owner, fmt.Sprintf("yes:shutdown:%d", time.Now().Add(-10*time.Minute).Unix())))
	if p.did("shutdown") {
		t.Fatal("an old confirmation was accepted")
	}
}

func TestSafeShutdownClosesAppsFirst(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	if !b.StartSafePower(false) {
		t.Fatal("could not start")
	}
	waitFor(t, 2*time.Second, func() bool { return p.did("shutdown") })
	if !p.did("close:1") || !p.did("close:2") {
		t.Fatalf("apps were not asked to close first: %v", p.acted)
	}
}

func TestSecondShutdownIsRefusedWhileOneRuns(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.closeTimeout = 300 * time.Millisecond
	if !b.StartSafePower(false) {
		t.Fatal("first one should start")
	}
	if b.StartSafePower(false) {
		t.Fatal("a second shutdown was accepted while one was running")
	}
	b.cancelPending(context.Background())
}

// stubborn keeps its windows open, like an app waiting on a Save box.
type stubborn struct{ *fakePlat }

func (s stubborn) CloseApp(pid int) error { s.record(fmt.Sprintf("close:%d", pid)); return nil }

func TestCancelStopsTheShutdown(t *testing.T) {
	tg := newFakeTG()
	p := stubborn{newFakePlat()}
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.closeTimeout = 400 * time.Millisecond
	b.StartSafePower(true)
	time.Sleep(40 * time.Millisecond)
	msg, err := b.Perform(context.Background(), "cancel", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "Cancelled") {
		t.Fatalf("unexpected answer: %q", msg)
	}
	time.Sleep(120 * time.Millisecond)
	if p.did("shutdown") {
		t.Fatal("it shut down after being cancelled")
	}
}

func TestSimpleActions(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	for _, action := range []string{"lock", "sleep", "hibernate", "play", "next", "prev", "mute"} {
		if _, err := b.Perform(context.Background(), action, ""); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	for _, want := range []string{"lock", "sleep", "hibernate", "media:playpause", "media:next", "media:prev", "vol:mute"} {
		if !p.did(want) {
			t.Fatalf("%s was not done: %v", want, p.acted)
		}
	}
}

func TestBrightnessIsClamped(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.Perform(context.Background(), "bright", "150")
	if p.bright != 100 {
		t.Fatalf("brightness 150 gave %d", p.bright)
	}
	b.Perform(context.Background(), "bright", "-20")
	if p.bright != 0 {
		t.Fatalf("brightness -20 gave %d", p.bright)
	}
}

func TestCloseByPID(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	if _, err := b.Perform(context.Background(), "close", "1"); err != nil {
		t.Fatal(err)
	}
	if !p.did("close:1") {
		t.Fatal("the window was not asked to close")
	}
}

// ---- the menu ----

func TestHubAndSubmenusAreOneTapApart(t *testing.T) {
	tg, p := newFakeTG(), newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	b.HandleUpdate(context.Background(), msg(owner, "/menu"))
	hub := tg.lastKeyboard()
	for _, want := range []string{"menu:power", "menu:screen", "menu:sound", "menu:apps", "a:shot", "a:status"} {
		if !contains(hub, want) {
			t.Fatalf("hub is missing %s: %v", want, hub)
		}
	}
	b.HandleUpdate(context.Background(), press(owner, "menu:power"))
	power := tg.lastKeyboard()
	if !contains(power, "ask:shutdown") || !contains(power, "menu:hub") {
		t.Fatalf("power menu is wrong: %v", power)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// ---- secrets ----

func TestTokenNeverLeaksIntoMessages(t *testing.T) {
	tg := &fakeTG{}
	tg.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, `{"ok":false,"description":"Unauthorized: bad token `+token+`"}`)
	}))
	p := newFakePlat()
	b := newTestBot(t, p, tg, Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30})
	_, err := b.tg.GetMe(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), token) {
		t.Fatal("the token leaked into the error text")
	}
}

// ---- config ----

func TestConfigParsing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.ini")
	if err := os.WriteFile(path, []byte("bot_token="+token+"\nowner_id=42\nclose_timeout_seconds=45\nnever_close=AnyDesk,TeamViewer.exe\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OwnerID != 42 || cfg.CloseTimeoutSeconds != 45 || len(cfg.NeverClose) != 2 || cfg.NeverClose[1] != "teamviewer" {
		t.Fatalf("bad parse: %+v", cfg)
	}
	if err := setKey(path, "owner_id", "77"); err != nil {
		t.Fatal(err)
	}
	cfg, _ = loadConfig(path)
	if cfg.OwnerID != 77 {
		t.Fatalf("setKey did not stick: %+v", cfg)
	}
	if err := os.WriteFile(path, []byte("close_timeout_seconds=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil {
		t.Fatal("a 2 second close timeout should be rejected")
	}
}

func TestSettingsAreValidated(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.ini")
	if err := os.WriteFile(cfgPath, []byte("bot_token="+token+"\nclose_timeout_seconds=30\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Desk{cfgPath: cfgPath, plat: newFakePlat(), act: newActivity(10), log: log.New(io.Discard, "", 0)}
	if err := d.SaveSettings(Settings{CloseTimeoutSeconds: 1}); err == nil {
		t.Fatal("1 second was accepted")
	}
	if err := d.SaveSettings(Settings{CloseTimeoutSeconds: 30, NeverClose: []string{" AnyDesk.exe", "bad,name", ""}}); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(d.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.NeverClose) != 1 || cfg.NeverClose[0] != "anydesk" {
		t.Fatalf("never_close was not cleaned: %v", cfg.NeverClose)
	}
}

// ---- the panel ----

func newTestPanel(t *testing.T) (*Panel, *Desk) {
	t.Helper()
	d := &Desk{
		cfgPath: filepath.Join(t.TempDir(), "config.ini"),
		plat:    newFakePlat(),
		act:     newActivity(20),
		log:     log.New(io.Discard, "", 0),
		cfg:     Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30},
	}
	d.bot = NewBot(d.cfg, NewTelegram("http://127.0.0.1:1", token), d.plat, d.log)
	p, err := NewPanel(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p, d
}

func get(t *testing.T, url string, cookie *http.Cookie) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, string(body)
}

func TestPanelRefusesAnyoneWithoutTheSession(t *testing.T) {
	p, _ := newTestPanel(t)
	base := "http://" + p.ln.Addr().String()
	res, _ := get(t, base+"/api/state", nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("state without a session gave %d", res.StatusCode)
	}
	res, _ = get(t, base+"/api/state", &http.Cookie{Name: "rd_session", Value: "guessed"})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a guessed session gave %d", res.StatusCode)
	}
	res, body := get(t, base+"/api/state", &http.Cookie{Name: "rd_session", Value: p.token})
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "TEST-PC") {
		t.Fatalf("the real session failed: %d %s", res.StatusCode, body)
	}
}

func TestPanelOnlyAcceptsJSONPosts(t *testing.T) {
	p, _ := newTestPanel(t)
	base := "http://" + p.ln.Addr().String()
	cookie := &http.Cookie{Name: "rd_session", Value: p.token}
	req, _ := http.NewRequest("POST", base+"/api/do", strings.NewReader(`{"action":"lock"}`))
	req.AddCookie(cookie)
	req.Header.Set("Content-Type", "text/plain")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("a plain-text post was accepted: %d", res.StatusCode)
	}
}

func TestPanelActionsGoThroughTheSameCode(t *testing.T) {
	p, d := newTestPanel(t)
	base := "http://" + p.ln.Addr().String()
	cookie := &http.Cookie{Name: "rd_session", Value: p.token}
	req, _ := http.NewRequest("POST", base+"/api/do", strings.NewReader(`{"action":"lock"}`))
	req.AddCookie(cookie)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("lock from the panel gave %d", res.StatusCode)
	}
	if !d.plat.(*fakePlat).did("lock") {
		t.Fatal("the panel action did not reach the platform")
	}
}

func TestPanelTokenPageSetsTheCookieOnce(t *testing.T) {
	p, _ := newTestPanel(t)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(p.URL())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("opening the panel URL gave %d", res.StatusCode)
	}
	var found bool
	for _, c := range res.Cookies() {
		if c.Name == "rd_session" && c.Value == p.token && c.HttpOnly {
			found = true
		}
	}
	if !found {
		t.Fatal("no HttpOnly session cookie was set")
	}
}
