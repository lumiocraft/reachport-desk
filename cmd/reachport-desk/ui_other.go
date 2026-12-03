//go:build !windows

package main

import (
	"errors"
	"log"
)

// The window is Win32 + WebView2, so it exists only on Windows. Everything that
// decides what the window shows lives in ui.go and is tested here; the preview
// command writes the same document to a file so the interface can be looked at
// on any machine.
func runApp(desk *Desk, logger *log.Logger, quiet bool) error {
	return errors.New("the Reachport Desk window needs Windows; use \"ReachportDesk preview <file>\" to look at the interface here")
}

// requestShow is a no-op where there is no window to show.
func requestShow() bool { return false }
