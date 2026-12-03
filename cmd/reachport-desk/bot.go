package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Bot is the Telegram side of Reachport Desk. It never decides anything about
// authorization on its own: HandleUpdate is the only door, and it checks the
// sender against the paired account before anything else happens.
type Bot struct {
	cfg Config
	tg  *Telegram
	p   Platform
	log *log.Logger

	closeTimeout time.Duration // how long apps get to close politely
	forceGrace   time.Duration // warning time before force-closing leftovers
	poll         time.Duration
	confirmTTL   time.Duration
	retryEvery   time.Duration // wait between attempts when the network is not up yet
	resumeTick   time.Duration
	wall         func() time.Time
	now          func() time.Time

	// Pairing (only while owner_id is not set): a code shown in the control panel
	// proves the person pairing is physically at the laptop.
	onEvent    func(kind, text string) // the panel's activity log
	onPair     func(id int64)          // saves owner_id and activates the bot
	pairCode   string
	pairExpiry time.Time
	pairTries  int
	pairFails  int

	announcePending bool // owner has not pressed Start in the bot yet, so Telegram refuses to deliver

	mu       sync.Mutex
	cancelOp context.CancelFunc
	wg       sync.WaitGroup
}

func NewBot(cfg Config, tg *Telegram, p Platform, l *log.Logger) *Bot {
	return &Bot{
		cfg: cfg, tg: tg, p: p, log: l,
		closeTimeout: time.Duration(cfg.CloseTimeoutSeconds) * time.Second,
		forceGrace:   10 * time.Second,
		poll:         time.Second,
		confirmTTL:   60 * time.Second,
		retryEvery:   10 * time.Second,
		resumeTick:   10 * time.Second,
		wall:         time.Now,
		now:          time.Now,
	}
}

func (b *Bot) event(kind, text string) {
	if b.onEvent != nil {
		b.onEvent(kind, text)
	}
}

func (b *Bot) say(ctx context.Context, text string, kb Keyboard) {
	if err := b.tg.Send(ctx, b.cfg.OwnerID, text, kb); err != nil {
		b.log.Printf("send failed: %v", err)
	}
}

// HandleUpdate is the only entry point for outside input. Authorization is decided here.
func (b *Bot) HandleUpdate(ctx context.Context, u Update) {
	if m := u.Message; m != nil {
		if m.From == nil || m.Chat.Type != "private" {
			return
		}
		if b.cfg.OwnerID == 0 {
			b.handlePairing(ctx, m)
			return
		}
		if m.From.ID != b.cfg.OwnerID || m.Chat.ID != b.cfg.OwnerID {
			b.log.Printf("ignored message from unauthorized user id %d", m.From.ID)
			return
		}
		if m.Date > 0 && b.now().Unix()-m.Date > 120 {
			return // stale command that sat in Telegram's queue while the laptop was off or asleep
		}
		if b.takePending() && commandOf(m.Text) == "/start" {
			b.Announce(ctx, "start")
			return
		}
		b.handleText(ctx, m.Text)
		return
	}
	if q := u.CallbackQuery; q != nil {
		if b.cfg.OwnerID == 0 || q.From.ID != b.cfg.OwnerID || q.Message == nil || q.Message.Chat.ID != b.cfg.OwnerID {
			b.log.Printf("ignored button press from unauthorized user id %d", q.From.ID)
			return
		}
		b.takePending()
		b.handleCallback(ctx, q)
	}
}

// takePending reports whether an announcement was waiting for the owner to press Start.
func (b *Bot) takePending() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.announcePending
	b.announcePending = false
	return p
}

func commandOf(text string) string {
	f := strings.Fields(text)
	if len(f) == 0 || !strings.HasPrefix(f[0], "/") {
		return ""
	}
	c, _, _ := strings.Cut(strings.ToLower(f[0]), "@")
	return c
}

func (b *Bot) handleText(ctx context.Context, text string) {
	cmd := commandOf(text)
	if cmd == "" {
		b.hub(ctx)
		return
	}
	arg := ""
	if f := strings.Fields(text); len(f) > 1 {
		arg = strings.TrimSpace(strings.Join(f[1:], " "))
	}
	switch cmd {
	case "/start", "/menu", "/help":
		b.hub(ctx)
	case "/power":
		b.powerMenu(ctx)
	case "/whoami":
		b.say(ctx, fmt.Sprintf("Your Telegram user id is %d.", b.cfg.OwnerID), nil)
	case "/shutdown":
		b.ask(ctx, "shutdown")
	case "/restart":
		b.ask(ctx, "restart")
	case "/sleep":
		b.act(ctx, "sleep", "")
	case "/hibernate":
		b.act(ctx, "hibernate", "")
	case "/lock":
		b.act(ctx, "lock", "")
	case "/cancel":
		b.act(ctx, "cancel", "")
	case "/screenshot", "/shot":
		b.act(ctx, "shot", "")
	case "/status", "/battery":
		b.act(ctx, "status", "")
	case "/apps":
		b.act(ctx, "apps", "")
	case "/volup":
		b.act(ctx, "volup", "")
	case "/voldown":
		b.act(ctx, "voldown", "")
	case "/mute":
		b.act(ctx, "mute", "")
	case "/play", "/pause":
		b.act(ctx, "play", "")
	case "/next":
		b.act(ctx, "next", "")
	case "/prev":
		b.act(ctx, "prev", "")
	case "/brightness":
		b.act(ctx, "bright", arg)
	case "/open":
		if arg == "" {
			b.say(ctx, "Usage: /open notepad\nOr pick one from Apps in the menu.", nil)
		} else {
			b.act(ctx, "open", arg)
		}
	case "/close":
		if arg == "" {
			b.say(ctx, "Usage: /close chrome", nil)
		} else {
			b.act(ctx, "closename", arg)
		}
	case "/kill":
		if arg == "" {
			b.say(ctx, "Usage: /kill chrome\nForce closes the app, and unsaved work in it is lost.", nil)
		} else {
			b.act(ctx, "killname", arg)
		}
	default:
		b.hub(ctx)
	}
}

// ---- the menu ----

func (b *Bot) hub(ctx context.Context) {
	b.say(ctx, b.summaryLine()+"\n\nPick a group. Every action here is the same as the one in the control panel on the laptop.", hubKeyboard())
}

// summaryLine is the one line the chat shows about the laptop. Short on purpose:
// it is read on a phone, in a hurry.
func (b *Bot) summaryLine() string {
	m := b.p.Metrics()
	parts := []string{m.Host}
	if m.BatteryPct >= 0 {
		parts = append(parts, batteryShort(m))
	} else {
		parts = append(parts, "no battery")
	}
	if m.UptimeSec > 0 {
		parts = append(parts, "up "+shortDuration(time.Duration(m.UptimeSec)*time.Second))
	}
	return "Reachport · laptop online\n" + strings.Join(parts, " · ")
}

func batteryShort(m Metrics) string {
	switch {
	case m.PluggedIn && m.BatteryPct == 100:
		return "100% charged"
	case m.PluggedIn:
		return fmt.Sprintf("%d%% charging", m.BatteryPct)
	default:
		return fmt.Sprintf("%d%% on battery", m.BatteryPct)
	}
}

func hubKeyboard() Keyboard {
	return Keyboard{
		{{"Power", "menu:power"}, {"Screen", "menu:screen"}, {"Sound", "menu:sound"}},
		{{"Apps", "menu:apps"}, {"Screenshot", "a:shot"}, {"Status", "a:status"}},
	}
}

func backRow() []Button { return []Button{{"Back", "menu:hub"}} }

func (b *Bot) powerMenu(ctx context.Context) {
	b.say(ctx, "Power\nShut down and Restart are safe: every app is asked to close first, and you confirm before anything happens.", Keyboard{
		{{"Shut down", "ask:shutdown"}, {"Restart", "ask:restart"}},
		{{"Sleep", "a:sleep"}, {"Hibernate", "a:hibernate"}},
		{{"Lock", "a:lock"}},
		{{"Cancel shutdown", "a:cancel"}},
		backRow(),
	})
}

func (b *Bot) screenMenu(ctx context.Context) {
	br := "unknown"
	if m := b.p.Metrics(); m.Brightness >= 0 {
		br = fmt.Sprintf("%d%%", m.Brightness)
	}
	b.say(ctx, "Screen\nBrightness is now "+br+". It works on laptop panels, not on most external monitors.", Keyboard{
		{{"Screenshot", "a:shot"}},
		{{"Dim", "a:brdown"}, {"Brighten", "a:brup"}},
		backRow(),
	})
}

func (b *Bot) soundMenu(ctx context.Context) {
	b.say(ctx, "Sound and media", Keyboard{
		{{"Quieter", "a:voldown"}, {"Mute", "a:mute"}, {"Louder", "a:volup"}},
		{{"Previous", "a:prev"}, {"Play or pause", "a:play"}, {"Next", "a:next"}},
		backRow(),
	})
}

// Announce tells the owner the laptop is on, with the menu attached. kind is "start"
// (program started: boot or sign-in) or "resume" (woke from sleep). It retries for a
// couple of minutes because Wi-Fi is often not up yet right after boot or wake.
func (b *Bot) Announce(ctx context.Context, kind string) {
	var sb strings.Builder
	if kind == "resume" {
		sb.WriteString("Laptop woke up\n")
	} else {
		sb.WriteString("Laptop is on\n")
	}
	fmt.Fprintf(&sb, "%s · %s\n", b.wall().Format("Mon 2 Jan, 15:04"), batteryShort(b.p.Metrics()))
	if kind != "resume" {
		if up := b.p.Metrics().UptimeSec; up > 0 && up < 15*60 {
			sb.WriteString("Windows booted a moment ago\n")
		} else if up > 0 {
			sb.WriteString("You signed in, or Reachport started while Windows was already running\n")
		}
	}
	for i := 0; i < 15; i++ {
		err := b.tg.Send(ctx, b.cfg.OwnerID, sb.String(), hubKeyboard())
		if err == nil {
			b.tg.SetCommands(ctx) // may have failed earlier if the network was not up yet
			b.event("ok", "Told you in Telegram that the laptop is on")
			return
		}
		b.log.Printf("announce attempt %d failed: %v", i+1, err)
		if strings.Contains(err.Error(), "Forbidden") || strings.Contains(err.Error(), "chat not found") {
			// The owner never pressed Start in the bot: Telegram does not let a bot write first.
			b.mu.Lock()
			b.announcePending = true
			b.mu.Unlock()
			b.event("warn", "Telegram will not let the bot message you yet. Open the bot and press Start.")
			return
		}
		if !sleepCtx(ctx, b.retryEvery) {
			return
		}
	}
	b.event("error", "Could not reach Telegram to announce that the laptop is on")
}

// WatchResume notices the laptop waking from sleep: the loop's wall-clock jumps far past
// its own tick while the machine was suspended.
func (b *Bot) WatchResume(ctx context.Context) {
	last := b.wall()
	t := time.NewTicker(b.resumeTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := b.wall()
		gap := now.Sub(last)
		last = now
		if gap > 5*b.resumeTick+30*time.Second {
			b.log.Printf("resume from sleep detected (gap %s)", gap.Round(time.Second))
			b.event("info", "Laptop woke from sleep")
			b.Announce(ctx, "resume")
		}
	}
}

func (b *Bot) ask(ctx context.Context, what string) {
	verb := map[string]string{"shutdown": "Shut down", "restart": "Restart"}[what]
	ts := b.now().Unix()
	kb := Keyboard{{
		{"Yes, " + strings.ToLower(verb) + " safely", fmt.Sprintf("yes:%s:%d", what, ts)},
		{"No", "no"},
	}}
	b.say(ctx, fmt.Sprintf("%s the laptop?\n\nEvery open app is asked to close first (%ds). Apps that ignore it, like one waiting on a \"Save changes?\" box, are force-closed after a short warning, and unsaved work in them is lost.\n\nYou can cancel any time before it finishes.", verb, int(b.closeTimeout.Seconds())), kb)
}

func (b *Bot) handleCallback(ctx context.Context, q *CallbackQuery) {
	b.tg.Answer(ctx, q.ID, "")
	parts := strings.Split(q.Data, ":")
	switch parts[0] {
	case "menu":
		switch {
		case len(parts) == 1 || parts[1] == "hub":
			b.hub(ctx)
		case parts[1] == "power":
			b.powerMenu(ctx)
		case parts[1] == "screen":
			b.screenMenu(ctx)
		case parts[1] == "sound":
			b.soundMenu(ctx)
		case parts[1] == "apps":
			b.listApps(ctx)
		}
	case "ask":
		if len(parts) == 2 && (parts[1] == "shutdown" || parts[1] == "restart") {
			b.ask(ctx, parts[1])
		}
	case "no":
		b.tg.ClearButtons(ctx, q.Message.Chat.ID, q.Message.MessageID)
		b.say(ctx, "Nothing done.", nil)
	case "yes":
		b.tg.ClearButtons(ctx, q.Message.Chat.ID, q.Message.MessageID)
		if len(parts) != 3 || (parts[1] != "shutdown" && parts[1] != "restart") {
			return
		}
		ts, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || b.now().Sub(time.Unix(ts, 0)) > b.confirmTTL || b.now().Before(time.Unix(ts-5, 0)) {
			b.say(ctx, "That confirmation expired. Ask again.", nil)
			return
		}
		b.StartSafePower(parts[1] == "restart")
	case "a":
		if len(parts) == 2 {
			b.act(ctx, parts[1], "")
		}
	case "x": // close app from the list: x:<pid>:<name>
		if len(parts) >= 3 {
			pid, _ := strconv.Atoi(parts[1])
			b.closePID(ctx, pid, strings.Join(parts[2:], ":"))
		}
	case "o": // open preset
		if len(parts) >= 2 {
			b.act(ctx, "open", strings.Join(parts[1:], ":"))
		}
	}
}

var openPresets = [][2]string{
	{"Chrome", "chrome"}, {"Edge", "msedge"}, {"Notepad", "notepad"},
	{"Calculator", "calc"}, {"Explorer", "explorer"}, {"Settings", "ms-settings:"},
	{"Task Manager", "taskmgr"}, {"Spotify", "spotify"},
}

// act runs an action and reports the outcome in the chat.
func (b *Bot) act(ctx context.Context, action, arg string) {
	msg, err := b.Perform(ctx, action, arg)
	if err != nil {
		b.say(ctx, err.Error(), nil)
		return
	}
	if msg != "" {
		b.say(ctx, msg, nil)
	}
}

// Perform is the single implementation of every action, shared by the Telegram
// chat and the control panel, so the two can never drift apart. It returns the
// sentence to show the person, or an error whose text is already fit to show.
func (b *Bot) Perform(ctx context.Context, action, arg string) (string, error) {
	b.log.Printf("action: %s %s", action, arg)
	switch action {
	case "lock":
		if err := b.p.Lock(); err != nil {
			b.event("error", "Lock failed: "+err.Error())
			return "", fmt.Errorf("Could not lock: %v", err)
		}
		b.event("ok", "Locked the screen")
		return "Locked.", nil

	case "sleep":
		b.event("ok", "Going to sleep")
		if err := b.p.Sleep(); err != nil {
			b.event("error", "Sleep failed: "+err.Error())
			return "", fmt.Errorf("Could not sleep: %v", err)
		}
		return "Going to sleep. I cannot hear you until it wakes up.", nil

	case "hibernate":
		b.event("ok", "Hibernating")
		if err := b.p.Hibernate(); err != nil {
			b.event("error", "Hibernate failed: "+err.Error())
			return "", fmt.Errorf("Could not hibernate: %v", err)
		}
		return "Hibernating. I cannot hear you until it is turned on again.", nil

	case "cancel":
		return b.cancelPending(ctx)

	case "shot":
		img, err := b.p.Screenshot()
		if err != nil {
			b.event("error", "Screenshot failed: "+err.Error())
			return "", fmt.Errorf("Could not take a screenshot: %v", err)
		}
		if err := b.tg.SendImage(ctx, b.cfg.OwnerID, "screenshot.jpg", img, b.now().Format("2 Jan, 15:04:05")); err != nil {
			b.event("error", "Screenshot taken but not sent: "+err.Error())
			return "", fmt.Errorf("Took the screenshot but could not send it: %v", err)
		}
		b.event("ok", "Screenshot sent")
		return "", nil

	case "status":
		b.event("info", "Read the machine status")
		return statusText(b.p.Metrics()), nil

	case "volup", "voldown", "mute":
		dir := strings.TrimPrefix(action, "vol")
		if err := b.p.Volume(dir, 5); err != nil {
			b.event("error", "Volume failed: "+err.Error())
			return "", fmt.Errorf("Could not change the volume: %v", err)
		}
		msg := map[string]string{"up": "Volume up.", "down": "Volume down.", "mute": "Mute toggled."}[dir]
		b.event("ok", msg)
		return msg, nil

	case "play", "next", "prev":
		key := map[string]string{"play": "playpause", "next": "next", "prev": "prev"}[action]
		if err := b.p.Media(key); err != nil {
			b.event("error", "Media key failed: "+err.Error())
			return "", fmt.Errorf("Could not send the media key: %v", err)
		}
		msg := map[string]string{"play": "Play or pause sent.", "next": "Next track.", "prev": "Previous track."}[action]
		b.event("ok", msg)
		return msg, nil

	case "brup", "brdown", "bright":
		cur, err := b.p.Brightness()
		if err != nil {
			b.event("error", "Brightness unavailable: "+err.Error())
			return "", fmt.Errorf("No software brightness on this screen: %v", err)
		}
		target := cur
		switch {
		case action == "brup":
			target = cur + 10
		case action == "brdown":
			target = cur - 10
		default:
			n, err := strconv.Atoi(strings.TrimSuffix(arg, "%"))
			if err != nil {
				return fmt.Sprintf("Brightness is %d%%. Give a number from 0 to 100.", cur), nil
			}
			target = n
		}
		target = max(0, min(100, target))
		if err := b.p.SetBrightness(target); err != nil {
			b.event("error", "Brightness failed: "+err.Error())
			return "", fmt.Errorf("Could not set the brightness: %v", err)
		}
		msg := fmt.Sprintf("Brightness %d%%.", target)
		b.event("ok", msg)
		return msg, nil

	case "apps":
		b.listApps(ctx)
		return "", nil

	case "openmenu":
		var kb Keyboard
		var row []Button
		for _, p := range openPresets {
			row = append(row, Button{p[0], "o:" + p[1]})
			if len(row) == 2 {
				kb = append(kb, row)
				row = nil
			}
		}
		if len(row) > 0 {
			kb = append(kb, row)
		}
		kb = append(kb, backRow())
		b.say(ctx, "Open which app? Or type /open and a program name.", kb)
		return "", nil

	case "open":
		name := arg
		if name == "settings" {
			name = "ms-settings:"
		}
		if err := b.p.OpenApp(name); err != nil {
			b.event("error", "Open "+arg+" failed: "+err.Error())
			return "", fmt.Errorf("Could not open %s: %v", arg, err)
		}
		msg := "Opened " + arg + "."
		b.event("ok", msg)
		return msg, nil

	case "close":
		pid, err := strconv.Atoi(arg)
		if err != nil {
			return "", fmt.Errorf("Bad process id.")
		}
		if err := b.p.CloseApp(pid); err != nil {
			b.event("error", "Close failed: "+err.Error())
			return "", fmt.Errorf("Could not close it: %v", err)
		}
		b.event("ok", "Asked a window to close")
		return "Asked it to close. If it is still there, it may be waiting on a Save box.", nil

	case "closename", "killname":
		return b.byName(ctx, action == "killname", arg)
	}
	return "", fmt.Errorf("Unknown action.")
}

func shortName(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (b *Bot) listApps(ctx context.Context) {
	apps, err := b.p.ListApps()
	if err != nil {
		b.say(ctx, "Could not list the open windows: "+err.Error(), nil)
		return
	}
	if len(apps) == 0 {
		b.say(ctx, "No open app windows.", Keyboard{backRow()})
		return
	}
	var sb strings.Builder
	sb.WriteString("Open windows\nTap a name to ask it to close. Apps waiting on a Save box stay open.\n")
	var kb Keyboard
	var row []Button
	for i, a := range apps {
		if i >= 16 {
			sb.WriteString("and more…\n")
			break
		}
		fmt.Fprintf(&sb, "\n%s — %s", a.Name, shortName(a.Title, 40))
		row = append(row, Button{"Close " + shortName(a.Name, 14), fmt.Sprintf("x:%d:%s", a.PID, shortName(a.Name, 30))})
		if len(row) == 2 {
			kb = append(kb, row)
			row = nil
		}
	}
	if len(row) > 0 {
		kb = append(kb, row)
	}
	kb = append(kb, []Button{{"Open an app", "a:openmenu"}})
	kb = append(kb, backRow())
	b.say(ctx, sb.String(), kb)
}

func (b *Bot) closePID(ctx context.Context, pid int, name string) {
	apps, err := b.p.ListApps()
	if err != nil {
		b.say(ctx, err.Error(), nil)
		return
	}
	for _, a := range apps {
		if a.PID == pid && strings.HasPrefix(a.Name, strings.TrimSuffix(name, "…")) {
			if err := b.p.CloseApp(pid); err != nil {
				b.event("error", "Close "+a.Name+" failed: "+err.Error())
				b.say(ctx, "Could not close "+a.Name+": "+err.Error(), nil)
				return
			}
			b.event("ok", "Asked "+a.Name+" to close")
			b.say(ctx, "Asked "+a.Name+" to close. If it is still there, it may be waiting on a Save box.", nil)
			return
		}
	}
	b.say(ctx, "That app is already gone.", nil)
}

func (b *Bot) byName(ctx context.Context, force bool, name string) (string, error) {
	apps, err := b.p.ListApps()
	if err != nil {
		return "", fmt.Errorf("Could not list the open windows: %v", err)
	}
	n := 0
	for _, a := range apps {
		if strings.Contains(strings.ToLower(a.Name), strings.ToLower(name)) {
			if force {
				_ = b.p.KillApp(a.PID)
			} else {
				_ = b.p.CloseApp(a.PID)
			}
			n++
		}
	}
	switch {
	case n == 0:
		return "No open window matched \"" + name + "\".", nil
	case force:
		b.event("warn", fmt.Sprintf("Force-closed %d process(es) matching %q", n, name))
		return fmt.Sprintf("Force-closed %d process(es) matching %q.", n, name), nil
	default:
		b.event("ok", fmt.Sprintf("Asked %d app(s) matching %q to close", n, name))
		return fmt.Sprintf("Asked %d app(s) matching %q to close.", n, name), nil
	}
}

// ---- safe shutdown / restart ----

// StartSafePower begins the safe shutdown sequence. It is safe to call from either
// surface: a second call while one is running is refused, not queued.
func (b *Bot) StartSafePower(restart bool) bool {
	b.mu.Lock()
	if b.cancelOp != nil {
		b.mu.Unlock()
		return false
	}
	opCtx, cancel := context.WithCancel(context.Background())
	b.cancelOp = cancel
	b.mu.Unlock()
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			b.mu.Lock()
			b.cancelOp = nil
			b.mu.Unlock()
			cancel()
		}()
		b.safePower(opCtx, restart)
	}()
	return true
}

// Busy reports whether a shutdown is running right now.
func (b *Bot) Busy() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cancelOp != nil
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func names(apps []App) string {
	seen := map[string]bool{}
	var out []string
	for _, a := range apps {
		if !seen[a.Name] {
			seen[a.Name] = true
			out = append(out, a.Name)
		}
	}
	return strings.Join(out, ", ")
}

func (b *Bot) safePower(ctx context.Context, restart bool) {
	word := "shutdown"
	if restart {
		word = "restart"
	}
	cancelKB := Keyboard{{{"Cancel", "a:cancel"}}}
	bg := context.Background()
	b.log.Printf("safe %s started", word)
	b.event("info", "Safe "+word+" started")
	apps, err := b.p.ListApps()
	if err != nil {
		b.log.Printf("list apps failed: %v", err)
	}
	if len(apps) > 0 {
		b.say(bg, fmt.Sprintf("Closing %d app(s) before the %s: %s", len(apps), word, names(apps)), cancelKB)
		b.event("info", "Asking "+names(apps)+" to close")
		for _, a := range apps {
			_ = b.p.CloseApp(a.PID)
		}
		deadline := b.now().Add(b.closeTimeout)
		for {
			if !sleepCtx(ctx, b.poll) {
				return
			}
			apps, _ = b.p.ListApps()
			if len(apps) == 0 || b.now().After(deadline) {
				break
			}
		}
		if len(apps) > 0 {
			b.say(bg, fmt.Sprintf("Still open: %s\nProbably waiting on \"Save changes?\". Force-closing in %ds, and unsaved work in them is lost.", names(apps), int(b.forceGrace.Seconds())), cancelKB)
			b.event("warn", "Still open: "+names(apps)+". Force-closing after a warning.")
			if !sleepCtx(ctx, b.forceGrace) {
				return
			}
			apps, _ = b.p.ListApps()
			for _, a := range apps {
				_ = b.p.KillApp(a.PID)
			}
		}
	}
	if ctx.Err() != nil {
		return
	}
	b.say(bg, "Doing the "+word+" now.", nil)
	b.event("warn", "Doing the "+word+" now")
	if err := b.p.ShutdownNow(restart, 5); err != nil {
		b.say(bg, "The "+word+" command failed: "+err.Error(), nil)
		b.event("error", "The "+word+" command failed: "+err.Error())
	}
}

func (b *Bot) cancelPending(ctx context.Context) (string, error) {
	b.mu.Lock()
	c := b.cancelOp
	b.cancelOp = nil
	b.mu.Unlock()
	stopped := false
	if c != nil {
		c()
		stopped = true
	}
	err := b.p.AbortShutdown()
	switch {
	case err == nil:
		stopped = true
	case err != ErrNoShutdown:
		b.log.Printf("abort failed: %v", err)
	}
	if stopped {
		b.event("ok", "Cancelled the shutdown")
		return "Cancelled. Nothing will shut down.\nApps that were already closed stay closed.", nil
	}
	return "Nothing is pending, so there was nothing to cancel.", nil
}

const maxPairFails = 15

func (b *Bot) newCode() string {
	var n [4]byte
	_, _ = rand.Read(n[:])
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(n[:])%1000000)
}

// PairCode is what the control panel shows while it waits for the first message.
func (b *Bot) PairCode() (string, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pairCode == "" {
		return "", 0
	}
	return b.pairCode, time.Until(b.pairExpiry)
}

// handlePairing is the only thing the bot does until an owner is paired. It never touches the computer.
func (b *Bot) handlePairing(ctx context.Context, m *Message) {
	reply := func(s string) { _ = b.tg.Send(ctx, m.Chat.ID, s, nil) }
	text := strings.TrimSpace(m.Text)
	switch {
	case commandOf(text) == "/whoami":
		reply(fmt.Sprintf("Your Telegram user id is %d.\n\nSend /start to pair this bot with your account.", m.From.ID))
	case commandOf(text) == "/start":
		if b.pairFails >= maxPairFails {
			reply("Pairing is locked after too many wrong codes. Restart Reachport Desk on the laptop to try again.")
			return
		}
		if b.pairCode == "" || b.now().After(b.pairExpiry) || b.pairTries >= 5 {
			b.mu.Lock()
			b.pairCode, b.pairTries = b.newCode(), 0
			b.pairExpiry = b.now().Add(10 * time.Minute)
			b.mu.Unlock()
			b.event("info", "Pairing code shown in the panel, good for 10 minutes")
		}
		reply("To pair, type the 6-digit code shown in the Reachport Desk panel on the laptop.")
	case b.pairCode != "" && len(text) == 6 && strings.Trim(text, "0123456789") == "":
		if b.pairFails >= maxPairFails {
			return
		}
		if b.now().After(b.pairExpiry) {
			b.mu.Lock()
			b.pairCode = ""
			b.mu.Unlock()
			reply("That code expired. Send /start for a new one.")
			return
		}
		b.mu.Lock()
		b.pairTries++
		ok := subtle.ConstantTimeCompare([]byte(text), []byte(b.pairCode)) == 1
		if ok {
			b.pairCode = ""
		}
		b.mu.Unlock()
		if ok {
			b.log.Printf("paired with user id %d", m.From.ID)
			b.event("ok", "Paired with your Telegram account")
			if b.onPair != nil {
				b.onPair(m.From.ID)
			}
			return
		}
		b.pairFails++
		if b.pairTries >= 5 {
			b.mu.Lock()
			b.pairCode = ""
			b.mu.Unlock()
			reply("Wrong code. Send /start for a new one.")
		} else {
			reply("Wrong code, try again.")
		}
	}
}
