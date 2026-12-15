---
worth: later
added: 2026-12-16
---
# analog gamepad bridge: key depth as Xbox controller axes on Windows

## The idea

The FUN60 Pro has Hall effect switches. The firmware knows each key's depth (0–3.5 mm), but it
sends only on/off key presses over USB. The goal is to use 6–10 keys as analog axes, like the sticks
and triggers on an Xbox controller, for a flight sim on a Windows PC. Throttle and rudder don't need
esports latency, so ~100 Hz per key is plenty and ~30 Hz might be OK.

```
FUN60 (USB cable) → depth reports → fun60ctl → ViGEmBus virtual Xbox 360 pad → game
```

Scope: Windows, cable only. macOS is out, because a virtual gamepad there needs a signed DriverKit
driver. The dongle and Bluetooth are out, because simulation mode (below) is cable-only.

## Why it might work

The vendor web app ([app.monsgeek.com](https://app.monsgeek.com)) has a "simulation" mode. It shows
a key's live depth so you can feel where to put the actuation point. The app must receive that depth
from the board, so a depth report exists. The mode is only offered over the USB cable, not the dongle
or Bluetooth. That fits a bandwidth limit of the radio links.

A Panda3D forum post says sniffing FUN60 HID traffic showed no depth
([thread](https://discourse.panda3d.org/t/how-to-get-readings-from-he-magnetic-keyboard-exmp-fun60/31507)).
That person probably sniffed normal typing. The guess is that the app sends a command that turns
depth streaming on, and that normal typing never sends it.

## The unknown that settles `worth`

How does the depth reach the host, and how fast? The capture below answers it.

- **Which keys:** all keys in one report, a chosen list, or one key at a time. Simulation mode in the
  app may only watch one key. If so, fun60ctl could rotate the watched key across the 6–10 bound
  keys. Each key then updates N times slower, so the cost of switching keys decides if that works.
- **Which channel:** feature reports or input reports. Today's feature-report round trip
  (command → ~50 ms → `GET_REPORT`) gives only ~20 Hz, which is too slow if depth must be polled
  that way. Input reports pushed by the board would be much better. The board already pushes input
  report ID 5 on the vendor interface (`0F <layer>` on a layer change, see README), so a pushed depth
  report is plausible.
- **Format and rate:** which bytes hold the key index and the depth, the units (raw ADC or 0.01 mm),
  and how many reports arrive per second.

If the depth turns out to be one key at a time and slow to switch, the answer is `no` for multi-axis
use. Record why and keep the item as a `no`.

## Capture steps (Chrome on the PC, cable connected)

1. Open app.monsgeek.com in Chrome. Open DevTools → Console **before** you connect the board in
   the page.
2. Paste a logger that wraps `HIDDevice.prototype.sendFeatureReport`, `receiveFeatureReport`,
   `sendReport`, and listens for `inputreport` events on every device the page opens. Log the
   direction, report ID, a timestamp and the bytes as hex. The earlier `FC` capture used the same
   method with the feature-report methods only (see README, "Hardware results"). This time input
   reports matter most.
3. Connect the board in the page. Enter simulation mode on one key.
4. Press that key slowly to the bottom and back up, a few times. Then pick a second key and repeat.
   Then try two keys at once, if the app allows it.
5. Leave simulation mode. Save the whole console log to a file in the repo's `tmp/`.
6. Decode: the enter/leave commands, the key index, the depth bytes, the report rate. Then check
   whether the board accepts more than one key, and how long a key switch takes.

## After the capture, if it works

Write a plan with `planning:plan` for a `fun60ctl gamepad` command:

- A config that maps keys to axes: one key per trigger, or a key pair per stick axis (e.g. A/D →
  left stick X), plus a dead zone and a curve.
- Enter simulation/streaming mode on start, and always leave it on exit (Ctrl+C included), so the
  board doesn't stay in that mode.
- Feed the depths into a virtual Xbox 360 pad through ViGEmBus. ViGEmBus is retired upstream but still
  installs and works. Check what Go bindings exist, or call `ViGEmClient.dll` from Go.
- Decide what the keys do as keyboard keys at the same time. The game may see both a key press and
  an axis. A separate actuation layer with a deep actuation point, or unbound keys in the vendor
  app, might avoid that.
- The repo code to build on: `internal/proto/proto.go` (frames, checksum) and the HID open path in
  `main.go`. On Windows the vendor interface is `MI_02`, page `0xFFFF`, usage 2 (see README).
