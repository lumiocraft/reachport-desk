# Changelog

## 2.2.0

Reachport Desk is an installed Windows program now, not a page in a browser.

- **The window is the program.** The control panel was a loopback web server and
  a browser tab. It is a Win32 window with a WebView2 control, drawn from one
  document compiled into the executable: no server, no port, no session token,
  no browser, and no page on disk. Closing the window ends the program.
- **Windows 11 look.** A navigation rail with Overview, Controls, Open windows and
  Settings; one neutral grey ramp and a single warm amber accent that marks the
  one action on a screen; 4px control corners, 8px card corners, Segoe UI
  Variable; red, green and amber only where they mean something. Light and dark
  follow the Windows theme.
- **A real installer.** `ReachportDesk-Setup-<version>.exe` installs for the
  current user with no administrator prompt, adds Start Menu and optional desktop
  shortcuts, an Apps & features entry and an uninstaller, offers start-with-Windows,
  and checks for the WebView2 runtime on Windows 10.
- **No browser, ever.** The `open_panel` setting and the "Open Panel" shortcut are
  gone. Started at sign-in the program runs with no window on screen; opening it
  from the Start Menu shows the window of the copy that is already running.
- `ReachportDesk.exe preview <file>` writes the window's document to a file so the
  interface can be rendered and inspected on a machine that is not Windows.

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
