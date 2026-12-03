<p align="center">
  <img src="docs/screenshots/panel.png" alt="The Reachport Desk control panel: battery, processor, memory and disk on the left, controls and activity on the right" width="100%">
</p>

# Reachport Desk

Control your Windows laptop from your phone with the buttons in a private Telegram chat, or from the control panel on the laptop itself: shut down, restart, sleep, lock, screenshot, volume, brightness, open and close apps.

Two things make it different from a remote-desktop app:

- **Nothing connects into your laptop.** The program asks Telegram whether you sent anything. No open port, no server, no router change, no account except your own free Telegram bot.
- **Shutdowns are safe.** Every open app is asked to close first, you get a warning before anything is forced, and you can cancel until the last second.

One small program, one `config.ini`, no runtime, no installer framework, no paid plan.

## What it looks like

The panel is the program's window. It opens in your browser on `127.0.0.1`, follows your Windows light or dark setting, and every action on it is the same action the chat buttons run.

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
  <img src="docs/screenshots/chat.png" alt="The Telegram chat: status line, grouped buttons, a shutdown that explains itself" width="360">
</p>

These are real screenshots of the program running with a stand-in machine (`ReachportDesk.exe demo`), so no personal data is in them. The chat image is a drawing of the chat built from the exact strings the bot sends, not a photo of Telegram.

## Install

1. Download **ReachportDesk-Windows.zip** from the [latest release](../../releases/latest) and extract it into a folder you will keep. Nothing in it needs editing.
2. Double-click **Install.bat**. It unblocks the files, turns on start with Windows, starts the program, and your browser opens the control panel.
3. In the panel, paste a bot token. Get one free in Telegram: **@BotFather** → `/newbot` → pick a name and a username ending in `bot` → copy the token.
4. Open your bot in Telegram, press **Start**, then type the 6-digit code the panel shows. That code is the proof that you are the person sitting at this laptop.

Done. It now starts with Windows and messages you **"Laptop is on"** (time, battery, buttons) every time the laptop starts or wakes from sleep. Remove it with **Uninstall.bat**.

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

Closing the panel does not stop the program. Double-clicking `ReachportDesk.exe` again reopens the panel of the copy that is already running.

## The chat

`/menu` gives you the hub. Power, Screen, Sound and Apps open a group; Screenshot and Status act immediately. Every command also works as text: `/status` `/screenshot` `/apps` `/shutdown` `/restart` `/cancel` `/sleep` `/hibernate` `/lock` `/open <app>` `/close <app>` `/kill <app>` `/brightness 40`.

## How it works

<p align="center"><img src="docs/images/architecture.svg" alt="Phone, Telegram, and Reachport on the laptop" width="100%"></p>

The program long-polls Telegram over outbound HTTPS. Telegram never calls the laptop. The panel is an HTTP server bound to `127.0.0.1` with a random port and a random session token; the token is put in a cookie when the program opens the panel, so a page on another site cannot drive it and nothing on your network can reach it.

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
- The panel answers on loopback only, with a per-run session token and JSON-only POSTs.

Details and how to report a problem: [SECURITY.md](SECURITY.md). Anyone who controls your Telegram account controls your laptop through this bot, so turn on Telegram two-step verification.

## Limits

- It cannot turn on a laptop that is fully powered off, and cannot hear you while the laptop sleeps.
- A locked screen cannot be screenshotted. Brightness works on laptop panels, not on most external monitors.
- Windows 10 and 11, 64-bit.
- The panel is a local web page rather than a native window. It costs nothing, looks the same everywhere and needs no runtime, but it does mean a browser tab.

## Build from source

```
go test ./...
./scripts/build.sh v2.1.0     # dist/ReachportDesk.exe and dist/ReachportDesk-Windows.zip
```

Needs Go 1.22+ and `zip`. The icon, the version info shown in Explorer's Properties and the manifest (DPI aware, no admin rights) live in `cmd/reachport-desk/rsrc_windows_amd64.syso`, built from `winres/`.

```
ReachportDesk.exe demo        # the panel with a stand-in machine, for looking at the UI
ReachportDesk.exe version
```

The Windows-specific code is in `cmd/reachport-desk/platform_windows.go`; everything else (access control, pairing, confirmations, the safe-shutdown sequence, the panel and its session) is tested on any OS against a fake Telegram server and a fake computer.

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

Created by **Lumiocraft** ([lumiocraft](https://github.com/lumiocraft)). Released under the [MIT License](LICENSE). Copyright (c) 2026 Lumiocraft.

The panel uses [Inter](https://github.com/rsms/inter) by Rasmus Andersson under the SIL Open Font License 1.1 (`cmd/reachport-desk/assets/OFL.txt`).
