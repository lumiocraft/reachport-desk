//go:build windows

package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The program's window. A Win32 window with a WebView2 control inside it, drawn
// with the interface in ui.go. Nothing here starts a browser: the window is the
// program, and closing it ends the program.

const (
	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwcpRound                 = 2
	swHide                      = 0
	swRestore                   = 9
	swShow                      = 5
)

var (
	uiDwmapi          = windows.NewLazySystemDLL("dwmapi.dll")
	uiUser32          = windows.NewLazySystemDLL("user32.dll")
	procShowWindow    = uiUser32.NewProc("ShowWindow")
	procSetForeground = uiUser32.NewProc("SetForegroundWindow")
)

// runApp draws the window and blocks until it is closed. When quiet (started by
// Windows at sign-in) the window is created hidden, so the bot runs without a
// window on screen; opening the program from the Start Menu brings it up.
func runApp(desk *Desk, logger *log.Logger, quiet bool) error {
	html, err := uiHTML("")
	if err != nil {
		return err
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "Reachport Desk",
			Width:  1140,
			Height: 800,
			Center: true,
		},
	})
	if w == nil {
		return errors.New("the Microsoft WebView2 runtime is missing, so the window cannot be drawn. Windows 11 includes it; on Windows 10 install the Evergreen runtime from https://developer.microsoft.com/microsoft-edge/webview2/ and start Reachport Desk again")
	}
	defer w.Destroy()

	br := &bridge{desk: desk}
	for name, fn := range map[string]any{
		"state":      br.State,
		"apps":       br.Apps,
		"do":         br.Do,
		"settings":   br.Settings,
		"token":      br.Token,
		"screenshot": br.Screenshot,
	} {
		if err := w.Bind(name, fn); err != nil {
			return err
		}
	}

	applyWindowChrome(w.Window())

	if quiet {
		showWindow(w.Window(), swHide)
	} else {
		showWindow(w.Window(), swShow)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go desk.Start(ctx)

	// A second launch asks the running copy for its window instead of starting a
	// second bot.
	watchShowRequest(func() { showWindow(w.Window(), swRestore) })

	w.SetHtml(html)
	w.Run()
	return nil
}

// applyWindowChrome gives the window the Windows 11 title bar: dark when the
// system is dark, rounded corners like every other window on the desktop.
func applyWindowChrome(hwnd unsafe.Pointer) {
	if hwnd == nil || uiDwmapi.Load() != nil {
		return
	}
	dark := int32(0)
	if systemUsesDarkTheme() {
		dark = 1
	}
	uiDwmapi.NewProc("DwmSetWindowAttribute").Call(uintptr(hwnd), dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	corner := int32(dwmwcpRound)
	uiDwmapi.NewProc("DwmSetWindowAttribute").Call(uintptr(hwnd), dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)
}

// systemUsesDarkTheme reads the Windows setting the rest of the desktop follows.
func systemUsesDarkTheme() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return false
	}
	return v == 0
}

func showWindow(hwnd unsafe.Pointer, cmd int) {
	if hwnd == nil {
		return
	}
	procShowWindow.Call(uintptr(hwnd), uintptr(cmd))
	if cmd == swRestore || cmd == swShow {
		procSetForeground.Call(uintptr(hwnd))
	}
}

// showEventName is the event a second launch sets to ask for the window.
const showEventName = `Local\ReachportDeskShow`

// watchShowRequest waits, in the background, for another launch of the program
// to ask for this window.
func watchShowRequest(show func()) {
	name, err := windows.UTF16PtrFromString(showEventName)
	if err != nil {
		return
	}
	h, err := windows.CreateEvent(nil, 0, 0, name)
	if err != nil {
		return
	}
	go func() {
		for {
			if _, err := windows.WaitForSingleObject(h, windows.INFINITE); err != nil {
				return
			}
			show()
		}
	}()
}

// requestShow tells the running copy of the program to show its window.
func requestShow() bool {
	name, err := windows.UTF16PtrFromString(showEventName)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h) == nil
}
