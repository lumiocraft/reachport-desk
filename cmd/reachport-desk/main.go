package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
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
		case "preview":
			// Writes the window's document to a file, so the interface can be
			// looked at on a machine without Windows. Not part of the app's use.
			out := "reachport-preview.html"
			mode := ""
			if len(os.Args) > 2 {
				out = os.Args[2]
			}
			if len(os.Args) > 3 {
				mode = os.Args[3]
			}
			if err := writePreview(out, mode); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(out)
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
		logger.Printf("already running, asking it for its window")
		if !quiet && !requestShow() {
			logger.Printf("the running copy did not answer")
		}
		return
	}

	desk := NewDesk(version, dir, logger)

	notifier = func(title, text string) {
		desk.act.Add("info", strings.TrimSpace(title+": "+text))
		logger.Printf("notice: %s: %s", title, text)
	}

	// The window is the program. Closing it ends the program; started by Windows
	// at sign-in it opens hidden, so the bot runs without a window on screen.
	if err := runApp(desk, logger, quiet); err != nil {
		logger.Printf("could not open the window: %v", err)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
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
