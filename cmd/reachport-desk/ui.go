package main

import (
	"context"
	"embed"
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

//go:embed assets/*
var uiFS embed.FS

// bridgePlaceholder is where the window host puts the script that connects the
// page to the program. The shipped app leaves it empty: the host binds real Go
// functions. `ReachportDesk.exe preview` fills it with a stand-in so the same
// document can be looked at without a Windows machine.
const bridgePlaceholder = "<!--bridge-->"

// uiHTML is the whole interface in one document: the markup with its stylesheet,
// script and font inlined. The window loads this string directly, which is why
// there is no server, no port, no session token and no file for a browser to
// open. The interface is the program's window, not a web page.
func uiHTML(bridgeScript string) (string, error) {
	page, err := uiFS.ReadFile("assets/panel.html")
	if err != nil {
		return "", err
	}
	css, err := uiFS.ReadFile("assets/panel.css")
	if err != nil {
		return "", err
	}
	js, err := uiFS.ReadFile("assets/panel.js")
	if err != nil {
		return "", err
	}
	font, err := uiFS.ReadFile("assets/inter.woff2")
	if err != nil {
		return "", err
	}

	fontURI := "data:font/woff2;base64," + base64.StdEncoding.EncodeToString(font)
	style := strings.ReplaceAll(string(css), "/assets/inter.woff2", fontURI)

	out := string(page)
	out = strings.Replace(out, `<link rel="stylesheet" href="/assets/panel.css">`, "<style>\n"+style+"\n</style>", 1)
	out = strings.Replace(out, `<script src="/assets/panel.js"></script>`, "<script>\n"+string(js)+"\n</script>", 1)
	out = strings.Replace(out, bridgePlaceholder, bridgeScript, 1)
	if strings.Contains(out, "/assets/") {
		return "", errors.New("the interface still points at an asset file")
	}
	return out, nil
}

// bridge is the surface the interface is allowed to call. Every method is a thin
// wrapper around the same Desk call the Telegram buttons make, so the window and
// the chat cannot disagree about what an action does.
type bridge struct{ desk *Desk }

// State is what the window draws: one snapshot, polled by the page.
func (b *bridge) State() any { return b.desk.Snapshot() }

// Apps is the open-windows list, and the reason it could not be read, if any.
func (b *bridge) Apps() (map[string]any, error) {
	apps, err := b.desk.Apps()
	if err != nil {
		return map[string]any{"apps": []App{}, "error": err.Error()}, nil
	}
	return map[string]any{"apps": apps}, nil
}

// Do runs one action: the same call the chat buttons land on.
func (b *bridge) Do(action, arg string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return b.desk.Do(ctx, action, arg)
}

// Settings saves the panel's settings form.
func (b *bridge) Settings(s Settings) error { return b.desk.SaveSettings(s) }

// Token checks and saves the bot token on first run.
func (b *bridge) Token(token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return b.desk.SetToken(ctx, token)
}

// Screenshot returns the last screenshot as a data URL the page can show.
func (b *bridge) Screenshot() (string, error) {
	img, err := b.desk.Screenshot()
	if err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(img), nil
}
