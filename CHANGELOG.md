# Changelog

## 2.1.0

The panel rebuilt as liquid glass, and the app list stops offering the NVIDIA overlay.

- **A new look for the panel.** Frosted panes with a light edge and a specular sheen, three drifting colour fields behind them (amber, teal, rust) and a film of grain. Warm in both themes: dark `#14110e`, light `#efe7d8`. Amber is the action, teal is live, rose is destructive. No blue, no purple.
- **The chat drawing matches it.** `docs/preview/chat.html`, the source of the README's chat image, moved off Telegram's navy onto the same warm glass palette.
- **The app list never offers the NVIDIA overlay.** `NVIDIA Overlay`, `NVIDIA Share`, `nvsphelper` and `nvsphelper64` join the exclusion list, and hidden helper windows no longer appear: the query now checks `IsWindowVisible`. ListApps only; CloseApp and KillApp are unchanged. The query lives in one constant (`applist_script.go`) with a test.
- **The release carries `SHA256SUMS.txt`** next to the zip.

## 2.0.0

The first release of the new project: the same remote control, rebuilt around a real interface.

- **Control panel.** A local page on `127.0.0.1`, light and dark, with status, power, screen, sound, open windows, activity and settings. Every action on it runs the same code as the chat buttons.
- **A chat that fits on one screen.** Six buttons in two rows instead of nineteen, groups for Power, Screen, Sound and Apps, and no emoji in the interface.
- **One implementation of every action.** `Perform` is shared by the panel and the chat, so the two can never disagree about what a button does.
- **Copy that says what will happen.** Confirmations name the timeout, the force-close and what is lost, before you agree.
- **Settings in the panel.** Close timeout, never-close list and start with Windows, written back to `config.ini`.
- **No message boxes.** The panel is the program's surface; the background program never opens a dialog.
- **The app list leaves the overlay alone.** NVIDIA Overlay, NVIDIA Share and the `nvsphelper` processes are never offered as closeable, and hidden helper windows are filtered out of the list, so a safe shutdown cannot close the overlay by accident.
- **Session-token panel.** Loopback only, `HttpOnly` cookie, JSON-only POSTs, 401 for everything else.
- **A test suite for the decisions that matter**: authorization, pairing, confirmation, the safe sequence, cancellation, stale commands, token leaks, and the panel's session.
