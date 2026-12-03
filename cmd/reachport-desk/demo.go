package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"log"
	"os"
	"sync"
	"time"
)

// demoPlatform is a machine that is not there. It exists so the panel can be
// looked at, screenshotted and reviewed without a Windows laptop, and so the
// tests have a platform that behaves like the real one. `ReachportDesk.exe demo`
// runs it; nothing in it touches the computer or the network.
type demoPlatform struct {
	mu     sync.Mutex
	bright int
	apps   []App
	never  []string
}

func newDemoPlatform() *demoPlatform {
	return &demoPlatform{
		bright: 60,
		apps: []App{
			{PID: 4312, Name: "chrome", Title: "Reachport Desk — control panel"},
			{PID: 5580, Name: "Code", Title: "panel.css — reachport-desk"},
			{PID: 6021, Name: "Spotify", Title: "Spotify Premium"},
			{PID: 7788, Name: "explorer", Title: "Downloads"},
		},
	}
}

func (d *demoPlatform) SetNeverClose(n []string) { d.mu.Lock(); d.never = n; d.mu.Unlock() }

func (d *demoPlatform) Metrics() Metrics {
	return Metrics{
		Host:        "DESKTOP-8H2K",
		BatteryPct:  87,
		PluggedIn:   true,
		BatteryMins: 96,
		CPUPct:      14,
		RAMUsedGB:   6.4,
		RAMTotalGB:  15.8,
		DiskFreeGB:  214,
		DiskTotalGB: 476,
		UptimeSec:   2*3600 + 14*60,
		Brightness:  d.bright,
	}
}

func (d *demoPlatform) Lock() error                 { return nil }
func (d *demoPlatform) Sleep() error                { return nil }
func (d *demoPlatform) Hibernate() error            { return nil }
func (d *demoPlatform) ShutdownNow(bool, int) error { return nil }
func (d *demoPlatform) AbortShutdown() error        { return ErrNoShutdown }
func (d *demoPlatform) Volume(string, int) error    { return nil }
func (d *demoPlatform) Media(string) error          { return nil }
func (d *demoPlatform) OpenApp(string) error        { return nil }
func (d *demoPlatform) CloseApp(pid int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, a := range d.apps {
		if a.PID == pid {
			d.apps = append(d.apps[:i], d.apps[i+1:]...)
			return nil
		}
	}
	return nil
}
func (d *demoPlatform) KillApp(pid int) error { return d.CloseApp(pid) }

func (d *demoPlatform) ListApps() ([]App, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]App, len(d.apps))
	copy(out, d.apps)
	return out, nil
}

func (d *demoPlatform) Brightness() (int, error)    { return d.bright, nil }
func (d *demoPlatform) SetBrightness(pct int) error { d.bright = pct; return nil }
func (d *demoPlatform) Screenshot() ([]byte, error) { return demoShot() }

// demoShot draws a plain desktop so the screenshot preview has something real in it.
func demoShot() ([]byte, error) {
	const w, h = 1280, 800
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	wall := color.RGBA{0x2b, 0x30, 0x35, 0xff}
	draw.Draw(img, img.Bounds(), &image.Uniform{wall}, image.Point{}, draw.Src)
	// a few windows
	win := func(x, y, ww, hh int, c color.RGBA) {
		r := image.Rect(x, y, x+ww, y+hh)
		draw.Draw(img, r, &image.Uniform{c}, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(x, y, x+ww, y+26), &image.Uniform{color.RGBA{0x1d, 0x21, 0x25, 0xff}}, image.Point{}, draw.Src)
	}
	win(90, 80, 620, 380, color.RGBA{0xf4, 0xf3, 0xef, 0xff})
	win(620, 300, 520, 330, color.RGBA{0x1e, 0x22, 0x26, 0xff})
	win(180, 500, 380, 220, color.RGBA{0xff, 0xff, 0xff, 0xff})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// runDemo serves the panel against the demo machine. Used for screenshots, for
// review, and for anyone who wants to see the interface before installing.
// newDemoDesk is the desk the demo and the preview draw: a machine that is not
// there, so the window can be looked at without a Windows laptop and without a
// single piece of the owner's data.
func newDemoDesk(version, dir, mode string) *Desk {
	logger := log.New(os.Stderr, "demo ", log.LstdFlags)
	d := &Desk{
		version: version,
		dir:     dir,
		cfgPath: dir + "/config.ini",
		log:     logger,
		plat:    newDemoPlatform(),
		act:     newActivity(200),
		started: time.Now().Add(-12 * time.Minute),
		demo:    true,
	}
	d.cfg = Config{Token: "123456789:AAEdemo", OwnerID: 82415903, CloseTimeoutSeconds: 30}
	switch mode {
	case "setup":
		d.cfg = Config{CloseTimeoutSeconds: 30}
	case "pair":
		d.cfg = Config{Token: "123456789:AAEdemo", CloseTimeoutSeconds: 30}
	}
	d.botName = "reachport_desk_bot"
	d.connected = true
	bot := NewBot(d.cfg, NewTelegram("http://127.0.0.1:1", d.cfg.Token), d.plat, logger)
	if d.cfg.OwnerID == 0 {
		bot.pairCode = "418302"
		bot.pairExpiry = time.Now().Add(9*time.Minute + 12*time.Second)
	}
	bot.onEvent = d.act.Add
	d.bot = bot

	for i, e := range [][2]string{
		{"ok", "Connected to @reachport_desk_bot"},
		{"ok", "This laptop now answers only your Telegram account"},
		{"ok", "Reachport Desk is running"},
		{"info", "Laptop woke from sleep"},
		{"ok", "Told you in Telegram that the laptop is on"},
		{"ok", "Asked chrome to close"},
		{"ok", "Brightness 60%"},
	} {
		if mode == "pair" && i < 5 {
			continue // not paired yet, so nothing has been paired
		}
		d.act.AddAt(e[0], e[1], time.Now().Add(-time.Duration(70-10*i)*time.Minute))
	}
	return d
}

// runDemo opens the window on the stand-in machine. It is how the screenshots are
// taken and how the interface is reviewed without a Windows laptop.
func runDemo(version, dir string) {
	mode := ""
	if len(os.Args) > 2 {
		mode = os.Args[2]
	}
	if err := runApp(newDemoDesk(version, dir, mode), log.New(os.Stderr, "demo ", log.LstdFlags), false); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// writePreview writes the window's document to a file with a stand-in bridge, so
// the interface can be rendered and inspected on a machine that is not Windows.
// Nothing in the shipped program uses this.
func writePreview(out, mode string) error {
	d := newDemoDesk(version, ".", mode)
	state := d.Snapshot()
	apps, _ := d.Apps()

	stateJSON, err := json.Marshal(state)
	if err != nil {
		return err
	}
	appsJSON, err := json.Marshal(map[string]any{"apps": apps})
	if err != nil {
		return err
	}
	stub := "<script>\n" +
		"window.rp = {\n" +
		"  state: () => Promise.resolve(" + string(stateJSON) + "),\n" +
		"  apps: () => Promise.resolve(" + string(appsJSON) + "),\n" +
		"  do: (a, arg) => Promise.resolve('Done.'),\n" +
		"  settings: () => Promise.resolve(null),\n" +
		"  token: () => Promise.resolve(null),\n" +
		"  screenshot: () => Promise.reject(new Error('preview')),\n" +
		"};\n" +
		"</script>"

	html, err := uiHTML(stub)
	if err != nil {
		return err
	}
	return os.WriteFile(out, []byte(html), 0o644)
}
