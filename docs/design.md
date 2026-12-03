# The interface, and why it looks like this

This project is the same remote control as Reachport v1.0.2 with a different interface. v1.0.2 stays as it is; this one is where the UI and UX work happens. This file records the decisions so they can be argued with.

## The problem with the old surface

The old version talked to people through Windows message boxes and a PowerShell dialog generated as a string, and through nineteen emoji buttons in the chat. Three consequences:

1. Nothing on the laptop showed what the program knew: whether it was connected, which account was paired, what it had just done.
2. The two surfaces (chat, desktop) were written twice and drifted: different wording, different order of operations.
3. Message boxes interrupt. A background program that pops a dialog at sign-in is a program people uninstall.

## What replaces it

**One surface on the laptop: the control panel.** A page served on `127.0.0.1`, opened in the default browser, following the Windows light or dark setting. It is the program's window: status, controls, open windows, activity, settings, pairing. No message boxes anywhere in the program.

**One surface on the phone: the chat, grouped.** A hub of six buttons in two rows, then a group per kind of action. Screenshot and Status act immediately because they are the ones people use in a hurry.

**One implementation of every action.** `Bot.Perform` returns the sentence to show; the chat sends it as a message, the panel puts it in a toast and in the activity list. The two can not disagree, because there is one function.

## Visual language

Liquid glass over a warm dark room.

| | Dark | Light |
|---|---|---|
| Room | `#14110e` | `#efe7d8` |
| Ink | `#f1ebe0` | `#2b2218` |
| Muted | `#b4a998` | `#65584a` |
| Amber (action) | `#e9a24b` | `#c9741a` |
| Teal (live) | `#5fc4b0` | `#1f8a78` |
| Rose (destructive) | `#e0705f` | `#c4472f` |

- **Glass, not paper.** Every pane is one material: a low-alpha warm gradient, a 1px light edge, an inset highlight along the top, a soft outer shadow, and `backdrop-filter: blur(26px) saturate(150%)`. A single radial sheen sits at the top-left of each pane. It is declared once, in the `card, setup-card, banner, dialog, toast, topbar` rule, so the whole panel is one material rather than a pile of similar ones.
- **Something to blur.** Glass needs a room behind it: three drifting colour fields (amber, teal, rust) at 80px blur, a film of grain at 4.5%, and a vignette that darkens the edges. They are fixed, decorative, `aria-hidden`, and stop animating under `prefers-reduced-motion`.
- **Colour means something or it is not used.** Amber is the action you can take, teal is live (a connected bot, an ok activity line, the battery filling), rose is destructive and nothing else. There is no blue and no purple anywhere in the interface, including the chat drawing.
- **Type**: Inter for the interface (bundled, OFL, so the panel looks the same on every machine), Cascadia Mono or the system monospace for numbers, so digits do not jitter as they change. Labels are 11px uppercase with 0.11em tracking; body is 13 to 14px; the battery number is the largest thing on the page at 48px.
- **Radii**: 22px for panes, 14px for controls, 999px for chips, pills and toasts. One scale, used everywhere.
- **Depth is light, not lines.** Panes are separated by their edges and shadows, not by hairline rules; the only 1px rules left are inside a pane, where they separate rows of content.
- **Density**: 20 to 22px pane padding, 18px gutters, 64px top bar.

## Interaction rules

- **A destructive action explains itself before it happens.** Shut down and Restart open a dialog that names the timeout, the force-close and what is lost. The chat says the same thing in the same words.
- **The panel never asks a question it can answer.** Brightness shows `n/a` on a screen without software brightness instead of failing on click. The pairing code appears where the pairing happens.
- **Feedback is small and out of the way.** A one-line toast, bottom left, three seconds. The activity list keeps the history.
- **Polling is 2 seconds and cheap.** State comes from Win32 calls, not from a shell; the app list is cached for 3 seconds; brightness for 20. Nothing on the panel starts a PowerShell process on a timer.
- **Every number is tabular.** Battery, CPU, memory, disk and uptime do not shift width while you watch them.
- **Keyboard and screen readers**: real buttons and labels, `aria-live` on toasts, visible focus rings, `prefers-reduced-motion` turns off every transition.

## Setup and pairing

Setup is a three-step card, not a wizard: what to do in BotFather, what the token looks like, where to paste it. Pairing is a banner with the code at 30px and a countdown, because the code is the proof that the person pairing is at the laptop.

## What is deliberately not here

- No tray icon yet. The panel is opened by the program and reopened by starting the program again. A tray icon is the natural next step and needs its own Win32 work.
- No theme switch. It follows the system, like the rest of Windows. `html[data-theme="dark|light"]` exists only so the demo and the screenshots can pin a theme; nothing in the panel sets it.
- No settings for things nobody changes: the poll interval, the confirmation lifetime and the force-close grace are constants with a comment.
