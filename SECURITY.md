# Security

## What Reachport Desk can do

It can shut down, restart, sleep, hibernate and lock the machine, take a screenshot, change the volume and brightness, send media keys, list and close windows, and start programs. That is a lot, on purpose: it is a remote control for your own laptop. Treat access to it the way you treat access to the laptop itself.

## How access is controlled

**One paired Telegram account.** Until you pair, the bot touches nothing: it only answers with pairing instructions. After pairing, every message and every button press is checked against your Telegram user id and the chat id, and anything else is dropped without a reply. A message older than two minutes is ignored, so commands that sat in Telegram's queue while the laptop was asleep do not fire late.

**Pairing needs the laptop.** Pressing Start in the bot produces a 6-digit code that is shown only in the control panel on the laptop. It works for 10 minutes, allows 5 attempts per code, and pairing locks for the rest of the run after 15 wrong codes. Someone who has your Telegram account but not the laptop cannot pair.

**The bot token is a password.** It sits in `config.ini` next to the program, is never written to the log, and is scrubbed out of any error text before it is shown or logged. Anyone with the token can act as the bot, so do not paste it anywhere else. If it leaks, revoke it in @BotFather with `/revoke` and paste the new one into the panel.

**Two-step verification on Telegram.** Anyone who controls your Telegram account controls your laptop through this bot. Turn on two-step verification in Telegram, and use a screen lock on the phone.

## The control panel

The panel is an HTTP server that listens on `127.0.0.1` only, on a random port, for as long as the program runs. Requests from your network cannot reach it.

- Each run generates a random 24-byte session token. The program opens the panel with the token in the URL once; the page then stores it in an `HttpOnly`, `SameSite=Strict` cookie and redirects to a clean URL, so the token does not stay in the address bar or in history.
- Every `/api` request needs that cookie. Anything else gets a 401.
- POSTs must be `application/json`, which a cross-site form cannot send without a CORS preflight, and the session cookie is not sent cross-site in the first place.
- Bodies are capped at 64 KB. The panel serves no user-supplied files and stores nothing about you.

If the program is not running, the port is closed and the URL stops working.

## Network

Outbound HTTPS to `api.telegram.org` only. No inbound port, no relay, no account of ours, no analytics, no update check. The screenshot travels from your laptop to your own bot chat and nowhere else.

## What it cannot protect you from

- Someone at your unlocked laptop can open the panel and press anything.
- A program running as your Windows user can read `config.ini` and your browser's cookies. Local malware is outside what any of this can stop.
- It does not encrypt the disk. The token and settings are plain files, readable by your Windows account.

## Reporting a problem

Open an issue at <https://github.com/lumiocraft/reachport-desk/issues> with the version (`ReachportDesk.exe version`), what you did, and the last lines of `reachport.log`. The log never contains the token; check before you paste it anyway.
