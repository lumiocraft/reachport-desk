<p align="center">
  <img src="docs/screenshots/panel.png" alt="The Reachport Desk control panel: battery, processor, memory and disk on the left, controls and activity on the right" width="100%">
</p>

# Reachport Desk

Control your Windows laptop from your phone with the buttons in a private Telegram chat, or from the control panel on the laptop itself: shut down, restart, sleep, lock, screenshot, volume, brightness, open and close apps.

Two things make it different from a remote-desktop app:

- **Nothing connects into your laptop.** The program asks Telegram whether you sent anything. No open port, no server, no router change, no account except your own free Telegram bot.
- **Shutdowns are safe.** Every open app is asked to close first, you get a warning before anything is forced, and you can cancel until the last second.

One small program, one setup file, one `config.ini`, no account, no paid plan.

## Start here

1. Download **ReachportDesk-Setup-2.2.0.exe** from the [latest release](../../releases/latest) and run it. It installs for you alone, no administrator password.
2. Open **Reachport Desk** from the Start Menu and paste a Telegram bot token into the window. Get one free in Telegram: **@BotFather** → `/newbot`.
3. Open your bot in Telegram, press **Start**, then type the 6-digit code the window shows. The laptop then messages you **"Laptop is on"** whenever it starts or wakes.

## What it looks like

The control panel is the program's own window, not a page in a browser. It looks and behaves like any other Windows 11 program: a navigation rail, your Windows light or dark theme, and every action on it is the same action the chat buttons run.

<p align="center">
  <img src="docs/screenshots/panel.png" alt="Control panel, light theme" width="49%">
  <img src="docs/screenshots/panel-dark.png" alt="Control panel, dark theme" width="49%">
</p>

<p align="center">
  <img src="docs/screenshots/setup.png" alt="First run: paste a bot token" width="32%">
  <img src="docs/screenshots/pairing.png" alt="Pairing: a code that only the person at the laptop can read" width="66%">
</p>

The chat is the same product on your phone. Six buttons in two rows, one tap to a group, and no wall of nineteen buttons:

<p align="center">
  <img src="docs/screenshots/chat.png" alt="The Telegram chat: the laptop's status line, six group buttons, and the Power menu with its shutdown explanation" width="360">
</p>

These are real screenshots of the program running with a stand-in machine (`ReachportDesk.exe demo`), so no personal data is in them. The chat image is a drawing of the chat built from the exact strings the bot sends, not a photo of Telegram.

## Install

1. Download **ReachportDesk-Setup-2.2.0.exe** from the [latest release](../../releases/latest) and run it. It installs for you alone, without an administrator password: the program goes into your own AppData folder, a **Reachport Desk** shortcut appears in the Start Menu, and it is listed in Windows Settings → Apps so you can uninstall it like anything else. The setup also offers a desktop shortcut and start-with-Windows.
2. Open **Reachport Desk** from the Start Menu. The program's own window opens. Paste a bot token into it. Get one free in Telegram: **@BotFather** → `/newbot` → pick a name and a username ending in `bot` → copy the token.
3. Open your bot in Telegram, press **Start**, then type the 6-digit code the window shows. That code is the proof that you are the person sitting at this laptop.

Done. It messages you **"Laptop is on"** (time, battery, buttons) every time the laptop starts or wakes from sleep. There is also **ReachportDesk-Windows.zip** if you would rather not install anything: unzip it anywhere and run the program from that folder.

The release also carries **SHA256SUMS.txt**. To check the zip you downloaded is the one that was built:

```
sha256sum -c SHA256SUMS.txt
```

Windows may show "protected your PC" because the program is not code-signed: **More info → Run anyway**.

## The panel

- **Status**: battery and charge time, processor, memory, disk, uptime.
- **Power**: shut down, restart, sleep, hibernate, lock, cancel a shutdown that is already running.
- **Screen**: a screenshot you can look at right there, and brightness for laptop panels.
- **Sound and media**: quieter, mute, louder, previous, play or pause, next.
- **Open windows**: what is open, close it politely, or open a program by name.
- **Activity**: what the program and the chat have done this session.
- **Settings**: how long apps get to close during a safe shutdown, programs that must never be closed, and start with Windows.

Closing the window stops the program. Opening Reachport Desk again from the Start Menu, or double-clicking the program, brings back the window of the copy that is already running rather than starting a second one.

**No browser is involved anywhere.** The window is drawn by the program itself. Closing it ends the program; opening Reachport Desk again from the Start Menu brings the window back, and started by Windows at sign-in it runs with no window on screen until you open it.

## The chat

`/menu` gives you the hub. Power, Screen, Sound and Apps open a group; Screenshot and Status act immediately. Every command also works as text: `/status` `/screenshot` `/apps` `/shutdown` `/restart` `/cancel` `/sleep` `/hibernate` `/lock` `/open <app>` `/close <app>` `/kill <app>` `/brightness 40`.

## How it works

<p align="center"><img src="docs/images/architecture.svg" alt="Phone, Telegram, and Reachport on the laptop" width="100%"></p>

The program long-polls Telegram over outbound HTTPS. Telegram never calls the laptop. The window is a Win32 window with a WebView2 control inside it, drawn from one document compiled into the program: no server, no port, no session token, and no file on disk for a browser to open. The buttons on it call the same Go functions the chat buttons do.

## Safe shutdown

<p align="center"><img src="docs/images/safe-shutdown.svg" alt="Safe shutdown sequence" width="100%"></p>

Apps that show a "Save changes?" box do not close by themselves. Reachport tells you which ones are still open, waits 10 seconds so you can cancel, then force-closes only those. Anything unsaved in them is lost, and the confirmation message says so before you agree.

## Settings

Everything lives in `config.ini` next to the program, and the panel writes it for you:

- `close_timeout_seconds` (default 30, 5 to 600): how long apps get to close politely.
- `never_close`: programs whose windows must never be closed or force-closed, comma separated and without `.exe`. Example: `never_close=AnyDesk,TeamViewer`.

## Safety

- Only the Telegram account you paired can use it. Everyone else is ignored, in private chats and in groups.
- Pairing needs a code that appears only on the laptop screen, in the panel.
- The bot token stays in `config.ini` next to the program and is never logged or sent anywhere.
- Shutdown and restart need a confirmation that expires after 60 seconds.
- The window has no server behind it: nothing listens on a port, so there is nothing on your network to reach.

Details and how to report a problem: [SECURITY.md](SECURITY.md). Anyone who controls your Telegram account controls your laptop through this bot, so turn on Telegram two-step verification.

## Limits

- It cannot turn on a laptop that is fully powered off, and cannot hear you while the laptop sleeps.
- A locked screen cannot be screenshotted. Brightness works on laptop panels, not on most external monitors.
- Windows 10 and 11, 64-bit.
- The window is drawn with the Microsoft WebView2 runtime. Windows 11 includes it; on Windows 10 the setup checks for it and offers Microsoft's download if it is missing.

## Build from source

```
go test ./...
./scripts/build.sh 2.2.0      # the setup program, the zip and the program itself, in dist/
```

Needs Go 1.22+, `zip` and [NSIS](https://nsis.sourceforge.io/) (`makensis`; set `MAKENSIS=/path/to/makensis` if it is not on PATH). The setup program is `package/installer.nsi`. The icon, the version info shown in Explorer's Properties and the manifest (DPI aware, no admin rights) live in `cmd/reachport-desk/rsrc_windows_amd64.syso`, built from `winres/` with `go-winres make --in winres/winres.json --out cmd/reachport-desk/rsrc`.

```
ReachportDesk.exe demo             # the window with a stand-in machine, for looking at the UI
ReachportDesk.exe preview out.html # the same document as a file, for rendering it anywhere
ReachportDesk.exe version
```

The Windows-specific code is in `cmd/reachport-desk/platform_windows.go` and the window host in `cmd/reachport-desk/ui_windows.go`; everything else (access control, pairing, confirmations, the safe-shutdown sequence, and the document the window draws) is tested on any OS against a fake Telegram server and a fake computer.

## Tests

`go test ./...` runs on Linux and covers the parts that decide whether something happens to your computer:

- a stranger's message and a button press do nothing at all, in private and in groups;
- an unpaired bot never touches the machine;
- pairing needs the code from the panel, and a wrong code never pairs;
- shutdown and restart always ask first, and an expired confirmation is refused;
- the safe sequence closes apps before it shuts down, refuses a second shutdown, and stops when cancelled;
- a command that sat in the queue for ten minutes while the laptop was asleep does not run;
- the token never appears in a message or an error;
- the panel refuses every request without its session, rejects non-JSON posts, and its actions run through the same code as the chat.

The Windows code paths (the Win32 calls behind the status numbers, the screenshot, the safe shutdown) are not covered by these tests: they need a real Windows machine. Running the release zip once on Windows and pressing every button is still the last check before a release.

## Credits

Created by **Ahmed Mohamed Gomaa** ([lumiocraft](https://github.com/lumiocraft)). Released under the [MIT License](LICENSE). Copyright (c) 2026 Ahmed Mohamed Gomaa (lumiocraft).

The panel uses [Inter](https://github.com/rsms/inter) by Rasmus Andersson under the SIL Open Font License 1.1 (`cmd/reachport-desk/assets/OFL.txt`).
