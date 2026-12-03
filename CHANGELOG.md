# Changelog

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
