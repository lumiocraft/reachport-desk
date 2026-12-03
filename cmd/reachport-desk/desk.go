package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Settings is what a person can change from the panel. It maps one to one onto
// config.ini, so the file stays the single source of truth.
type Settings struct {
	CloseTimeoutSeconds int      `json:"close_timeout_seconds"`
	NeverClose          []string `json:"never_close"`
	Autostart           bool     `json:"autostart"`
}

// State is everything the panel draws. It is built fresh on every request from
// cheap sources only: no shell, no network, no blocking call.
type State struct {
	Version     string    `json:"version"`
	Host        string    `json:"host"`
	NeedsSetup  bool      `json:"needs_setup"`
	Connected   bool      `json:"connected"`
	LinkError   string    `json:"link_error"`
	BotName     string    `json:"bot_name"`
	Paired      bool      `json:"paired"`
	OwnerID     int64     `json:"owner_id"`
	PairCode    string    `json:"pair_code"`
	PairSeconds int       `json:"pair_seconds"`
	Busy        bool      `json:"busy"`
	Metrics     Metrics   `json:"metrics"`
	Activity    []Event   `json:"activity"`
	Settings    Settings  `json:"settings"`
	StartedAt   time.Time `json:"started_at"`
	AppUptime   int64     `json:"app_uptime_sec"`
}

// Desk owns the program: the config file, the platform, the bot, and the state
// the panel reads. Both surfaces go through it, so neither can act on its own.
type Desk struct {
	version string
	dir     string
	cfgPath string
	log     *log.Logger
	plat    Platform
	act     *Activity
	started time.Time

	mu        sync.RWMutex
	cfg       Config
	bot       *Bot
	tg        *Telegram
	connected bool
	botName   string
	linkError string
	running   bool
	stop      context.CancelFunc

	appsMu sync.Mutex
	apps   []App
	appsAt time.Time

	demo bool // set by the demo runner: no network, no Telegram
}

func NewDesk(version, dir string, logger *log.Logger) *Desk {
	d := &Desk{
		version: version,
		dir:     dir,
		cfgPath: filepath.Join(dir, "config.ini"),
		log:     logger,
		plat:    newPlatform(),
		act:     newActivity(200),
		started: time.Now(),
	}
	cfg, err := loadConfig(d.cfgPath)
	switch {
	case err == nil:
		d.cfg = cfg
		d.plat.SetNeverClose(cfg.NeverClose)
	case errors.Is(err, ErrTokenMissing), errors.Is(err, ErrTokenBad), os.IsNotExist(unwrap(err)):
		// Not set up yet: the panel opens on the setup screen.
	default:
		d.linkError = err.Error()
	}
	return d
}

// NeedsSetup reports whether the bot token is still missing.
func (d *Desk) NeedsSetup() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.cfg.Token == ""
}

// SetToken checks a bot token with Telegram, saves it, and starts the bot.
func (d *Desk) SetToken(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if !tokenRe.MatchString(token) {
		return errors.New("That does not look like a bot token. It looks like 123456789:AAE… Copy it from BotFather again.")
	}
	tg := NewTelegram(os.Getenv("REACHPORT_API"), token)
	name, err := tg.GetMe(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "Unauthorized") || strings.Contains(err.Error(), "Not Found") {
			return errors.New("Telegram rejected that token. Check it in BotFather, or create a new bot.")
		}
		return fmt.Errorf("Could not reach Telegram: %v", err)
	}
	if err := setKey(d.cfgPath, "bot_token", token); err != nil {
		return fmt.Errorf("Could not save config.ini: %v", err)
	}
	d.mu.Lock()
	d.cfg.Token = token
	d.tg = tg
	d.botName = name
	d.connected = true
	d.linkError = ""
	d.mu.Unlock()
	d.act.Add("ok", "Connected to @"+name)
	go d.Start(context.Background())
	return nil
}

// Start connects to Telegram and keeps the bot running until ctx is cancelled.
func (d *Desk) Start(ctx context.Context) {
	d.mu.Lock()
	if d.running || d.cfg.Token == "" {
		d.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	d.stop = cancel
	d.running = true
	cfg := d.cfg
	tg := d.tg
	d.mu.Unlock()

	if tg == nil {
		tg = NewTelegram(os.Getenv("REACHPORT_API"), cfg.Token)
		d.mu.Lock()
		d.tg = tg
		d.mu.Unlock()
	}
	bot := NewBot(cfg, tg, d.plat, d.log)
	bot.onEvent = d.act.Add
	bot.onPair = func(id int64) {
		if err := setKey(d.cfgPath, "owner_id", fmt.Sprint(id)); err != nil {
			d.act.Add("error", "Paired, but config.ini could not be saved: "+err.Error())
			return
		}
		d.mu.Lock()
		d.cfg.OwnerID = id
		bot.cfg.OwnerID = id
		d.mu.Unlock()
		d.act.Add("ok", "This laptop now answers only your Telegram account")
		go bot.Announce(runCtx, "start")
		go bot.WatchResume(runCtx)
	}
	d.mu.Lock()
	d.bot = bot
	d.mu.Unlock()

	name, err := tg.GetMe(runCtx)
	if err != nil {
		d.log.Printf("Telegram check failed: %v", err)
		d.mu.Lock()
		d.connected = false
		d.linkError = err.Error()
		d.mu.Unlock()
		d.act.Add("error", "Could not reach Telegram: "+err.Error())
		if strings.Contains(err.Error(), "Unauthorized") {
			return
		}
	} else {
		d.log.Printf("connected to Telegram as @%s", name)
		d.mu.Lock()
		d.connected = true
		d.botName = name
		d.linkError = ""
		d.mu.Unlock()
	}
	tg.SetCommands(runCtx)
	if cfg.OwnerID == 0 {
		d.act.Add("info", "Waiting for you to pair: open the bot in Telegram and press Start")
	} else {
		d.act.Add("ok", "Reachport Desk is running")
		go bot.Announce(runCtx, "start")
		go bot.WatchResume(runCtx)
	}
	d.pollLoop(runCtx, bot)
}

// pollLoop long-polls Telegram (outbound HTTPS only, no open port).
func (d *Desk) pollLoop(ctx context.Context, bot *Bot) {
	var offset int64
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		ups, err := bot.tg.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			d.log.Printf("poll error: %v (retry in %s)", err, backoff)
			d.mu.Lock()
			d.connected = false
			d.linkError = err.Error()
			d.mu.Unlock()
			sleepCtx(ctx, backoff)
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = 2 * time.Second
		d.mu.Lock()
		if !d.connected {
			d.connected = true
			d.linkError = ""
			d.act.Add("ok", "Back online")
		}
		d.mu.Unlock()
		for _, u := range ups {
			offset = u.UpdateID + 1
			bot.HandleUpdate(ctx, u)
		}
	}
}

func (d *Desk) botNow() *Bot {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.bot
}

// Snapshot builds the panel's state.
func (d *Desk) Snapshot() State {
	d.mu.RLock()
	cfg, connected, botName, linkErr := d.cfg, d.connected, d.botName, d.linkError
	bot := d.bot
	d.mu.RUnlock()

	st := State{
		Version:    d.version,
		Host:       hostName(),
		NeedsSetup: cfg.Token == "",
		Connected:  connected,
		LinkError:  linkErr,
		BotName:    botName,
		Paired:     cfg.OwnerID != 0,
		OwnerID:    cfg.OwnerID,
		Metrics:    d.plat.Metrics(),
		Activity:   d.act.List(),
		Settings: Settings{
			CloseTimeoutSeconds: cfg.CloseTimeoutSeconds,
			NeverClose:          cfg.NeverClose,
			Autostart:           autostartEnabled(),
		},
		StartedAt: d.started,
		AppUptime: int64(time.Since(d.started).Seconds()),
	}
	if bot != nil {
		st.Busy = bot.Busy()
		if code, left := bot.PairCode(); code != "" && left > 0 {
			st.PairCode = code
			st.PairSeconds = int(left.Seconds())
		}
	}
	if st.Metrics.Host == "" {
		st.Metrics.Host = st.Host
	}
	if d.demo {
		st.Host = st.Metrics.Host
	}
	return st
}

// Apps lists the open windows, cached briefly so the panel can ask often.
func (d *Desk) Apps() ([]App, error) {
	d.appsMu.Lock()
	defer d.appsMu.Unlock()
	if time.Since(d.appsAt) < 3*time.Second {
		return d.apps, nil
	}
	apps, err := d.plat.ListApps()
	if err != nil {
		return nil, err
	}
	d.apps, d.appsAt = apps, time.Now()
	return apps, nil
}

// Do runs an action from either surface.
func (d *Desk) Do(ctx context.Context, action, arg string) (string, error) {
	bot := d.botNow()
	if bot == nil {
		return "", errors.New("Reachport Desk is not connected to Telegram yet")
	}
	if d.demo && action == "shot" {
		_, err := d.Screenshot()
		return "", err
	}
	if action == "shutdown" || action == "restart" {
		if !bot.StartSafePower(action == "restart") {
			return "", errors.New("A shutdown is already running. Cancel it first.")
		}
		return "Closing apps first, then " + action + ". You can cancel from the panel or in Telegram.", nil
	}
	return bot.Perform(ctx, action, arg)
}

// Screenshot takes one and returns the JPEG bytes (the panel shows a preview).
func (d *Desk) Screenshot() ([]byte, error) {
	img, err := d.plat.Screenshot()
	if err != nil {
		return nil, err
	}
	d.act.Add("ok", "Screenshot taken in the panel")
	return img, nil
}

// SaveSettings writes the panel's settings back to config.ini and applies them.
func (d *Desk) SaveSettings(s Settings) error {
	if s.CloseTimeoutSeconds < 5 || s.CloseTimeoutSeconds > 600 {
		return errors.New("Close timeout must be between 5 and 600 seconds.")
	}
	clean := make([]string, 0, len(s.NeverClose))
	for _, n := range s.NeverClose {
		n = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(n, ".exe")))
		if n != "" && !strings.ContainsAny(n, ",=\n") {
			clean = append(clean, n)
		}
	}
	if err := setKey(d.cfgPath, "close_timeout_seconds", fmt.Sprint(s.CloseTimeoutSeconds)); err != nil {
		return err
	}
	if err := setKey(d.cfgPath, "never_close", strings.Join(clean, ",")); err != nil {
		return err
	}
	d.mu.Lock()
	d.cfg.CloseTimeoutSeconds = s.CloseTimeoutSeconds
	d.cfg.NeverClose = clean
	if d.bot != nil {
		d.bot.cfg.CloseTimeoutSeconds = s.CloseTimeoutSeconds
		d.bot.closeTimeout = time.Duration(s.CloseTimeoutSeconds) * time.Second
	}
	d.mu.Unlock()
	d.plat.SetNeverClose(clean)
	if s.Autostart != autostartEnabled() {
		if err := setAutostart(s.Autostart); err != nil {
			return fmt.Errorf("Could not change start with Windows: %v", err)
		}
	}
	d.act.Add("ok", "Settings saved")
	return nil
}

// Shutdown stops the bot loop. Used by tests and by --version style exits.
func (d *Desk) Shutdown() {
	d.mu.Lock()
	stop := d.stop
	d.running = false
	d.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func unwrap(err error) error {
	if u, ok := err.(interface{ Unwrap() error }); ok {
		return u.Unwrap()
	}
	return err
}
