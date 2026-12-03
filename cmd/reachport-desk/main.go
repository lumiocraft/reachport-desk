package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

var version = "dev"

// notifier is how background code reaches the person at the screen. The control
// panel is that surface: no message boxes, no console windows.
var notifier func(title, text string)

func notify(title, text string) {
	if notifier != nil {
		notifier(title, text)
	}
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	dir := filepath.Dir(exe)
	logger := openLog(dir)
	defer func() {
		if r := recover(); r != nil {
			logger.Printf("crashed: %v", r)
			os.Exit(1)
		}
	}()

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install":
			if err := installAutostart(exe); err != nil {
				fmt.Fprintln(os.Stderr, "could not turn on start with Windows:", err)
				os.Exit(1)
			}
			startDetached(exe)
			return
		case "uninstall":
			_ = removeAutostart()
			fmt.Println("Reachport Desk will no longer start with Windows.")
			return
		case "version", "--version":
			fmt.Println("Reachport Desk", version)
			return
		case "open":
			openRunningPanel(dir)
			return
		case "demo":
			runDemo(version, dir)
			return
		}
	}
	logger.Printf("Reachport Desk %s starting (args %v, folder %s)", version, os.Args[1:], dir)

	// Started by Windows at sign-in: no window, no browser.
	quiet := len(os.Args) > 1 && os.Args[1] == "--autostart"

	if !singleInstance() {
		logger.Printf("already running, opening its panel instead")
		if !quiet {
			if !openRunningPanel(dir) {
				notify("Reachport Desk", "Reachport Desk is already running. Its panel could not be opened; close it from Task Manager and start it again.")
			}
		}
		return
	}

	desk := NewDesk(version, dir, logger)
	panel, err := NewPanel(desk)
	if err != nil {
		logger.Printf("could not start the panel: %v", err)
		os.Exit(1)
	}
	defer panel.Close()
	writePanelURL(dir, panel.URL())
	defer clearPanelURL(dir)

	notifier = func(title, text string) {
		desk.act.Add("info", strings.TrimSpace(title+": "+text))
		logger.Printf("notice: %s: %s", title, text)
	}

	// The panel is the program's window. A person starting it gets it; Windows
	// starting it at sign-in does not, unless there is nothing set up yet.
	if !quiet || desk.NeedsSetup() {
		if err := openPanel(panel.URL()); err != nil {
			logger.Printf("could not open the panel in a browser: %v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go desk.Start(ctx)

	if desk.NeedsSetup() {
		logger.Printf("waiting for the bot token from the panel")
	} else {
		logger.Printf("running")
	}

	// Keep the process alive while the panel and the bot do the work. On Windows
	// this build has no console, so there is nothing to read from stdin.
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// openRunningPanel reads the panel URL the running instance published and hands
// it to the browser, so a second double-click opens the same window instead of
// starting a second copy.
func openRunningPanel(dir string) bool {
	url, err := os.ReadFile(panelURLPath(dir))
	if err != nil {
		return false
	}
	addr := strings.TrimPrefix(strings.TrimSpace(string(url)), "http://")
	host := addr
	if i := strings.IndexAny(addr, "/?"); i >= 0 {
		host = addr[:i]
	}
	c, err := net.DialTimeout("tcp", host, 700*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return openPanel(strings.TrimSpace(string(url))) == nil
}

func panelURLPath(dir string) string { return filepath.Join(dir, "panel.url") }

func writePanelURL(dir, url string) {
	_ = os.WriteFile(panelURLPath(dir), []byte(url), 0o600)
}

func clearPanelURL(dir string) {
	_ = os.Remove(panelURLPath(dir))
}

// openLog opens reachport.log next to the program (or in the temp folder if that is not writable).
func openLog(dir string) *log.Logger {
	for _, d := range []string{dir, os.TempDir()} {
		p := filepath.Join(d, "reachport.log")
		if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
			_ = os.Remove(p)
		}
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			return log.New(f, "", log.LstdFlags)
		}
	}
	return log.New(os.Stderr, "", log.LstdFlags)
}
