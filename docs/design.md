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

Paper and ink, hairline rules, one accent.

| | Light | Dark |
|---|---|---|
| Paper | `#f4f3ef` | `#131416` |
| Surface | `#ffffff` | `#191a1d` |
| Rule | `#e3e1da` | `#2a2c31` |
| Ink | `#17181a` | `#eceae4` |
| Muted | `#6d6e69` | `#9b9c96` |
| Accent (brick) | `#a2371f` | `#e17a5e` |
| Ok | `#2c6b4c` | `#6fbd93` |

- **Colour means something or it is not used.** Brick only for destructive actions and the brand dot; green only for a live connection; amber only for a warning. Everything else is ink on paper.
- **No gradients, no glass, no coloured shadows, no emoji.** Those are the things that make an interface look generated rather than designed. The one soft edge is the 10px blur behind the sticky top bar.
- **Type**: Inter for the interface (bundled, OFL, so the panel looks the same on every machine), Cascadia Mono or the system monospace for numbers, so digits do not jitter as they change. Labels are 11px uppercase with 0.1em tracking; body is 13 to 14px; the battery number is the only thing above 21px.
- **Radii**: 12px for cards, 8px for controls, 999px for status chips and toasts. One scale, used everywhere.
- **Density**: 20px card padding, 16px gutters, 60px top bar. Cards are sections, not floating tiles: no drop shadows except a 1px hint, no nested boxes.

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
- No theme switch. It follows the system, like the rest of Windows.
- No settings for things nobody changes: the poll interval, the confirmation lifetime and the force-close grace are constants with a comment.
