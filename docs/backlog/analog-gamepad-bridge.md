---
worth: yes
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
That person probably sniffed normal typing. The capture below confirms it: the app sends a command
that turns depth streaming on, and normal typing never sends it.

## Capture results (2026-12-16, Windows, Chrome, cable)

The app was captured with a DevTools logger that wrapped the `HIDDevice` send and receive methods and
listened for `inputreport` events. Keys pressed: Q a few times, then Q and W together and one at a
time to different depths, then Space. The capture had 2 commands and 981 depth reports over ~16 s.

**Start and stop.** One feature report on the vendor interface (`ffff:2`, the one fun60ctl
already uses), in the usual frame format with the checksum in byte 7:

```
1b 01 00 00 00 00 00 e3    depth streaming on
1b 00 00 00 00 00 00 e4    depth streaming off
```

The command names no key. The board streams every key, whichever key the app shows.

**Depth report.** Input report ID 5, pushed by the board on the *other* vendor collection
(`c:1,ffff:1`; the `0F <layer>` announcement is also report ID 5, likely on the same one), not on
`ffff:2`:

```
1b <depth lo> <depth hi> <key> 00 …    (31 bytes, rest zero)
```

- Depth is little-endian, in 0.01 mm: 0 at rest, ~3.64 mm at the bottom (max seen 365). Releasing
  a key ends with a report of 0.
- Key index: Q = `0x08`, W = `0x0E`, Space = `0x29`. That fits `column × 6 + row`, with Q in
  column 1, row 2, W in column 2, row 2, and Space in column 6, row 5. It's a guess from three keys,
  so check more keys before relying on it.

**Rate.** The board sends a report when a key moves ~0.1 mm (most steps are 10 units; fast moves
skip to 11–16), and nothing while keys are still. During movement, reports come ~2 ms apart, up to
77 in 100 ms. About a fifth arrive bunched in the same millisecond, likely Chrome delivering a batch.

**Several keys at once work.** With Q and W both pressed, their reports interleave report by
report. There is no single watched key and no switching cost, which was the main way this could
have failed.

**Open points:**

- Resolution is ~35 steps per key, which is coarse but fine for throttle and rudder. Smoothing
  would help.
- Not checked: whether keys still type normally while streaming is on, and whether the board
  stops streaming by itself (on a timeout, or when the host disconnects without sending "off").
- The capture file is not in the repo. Its findings are all here.

## Next: plan the command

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
  `main.go`. On Windows the command interface is `MI_02`, page `0xFFFF`, usage 2 (see README). The
  depth reports come on the collection with page `0xFFFF`, usage 1, so fun60ctl has to open that
  one too and read input reports from it.
