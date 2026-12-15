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
- Key index = `column × 6 + row`, counted from 0. Confirmed on 11 keys: Q `0x08`, W `0x0E`,
  E `0x14`, R `0x1A`, T `0x20`, Y `0x26` (row 2), A `0x09`, S `0x0F`, D `0x15`, F `0x1B` (row 3),
  Space `0x29` (column 6, row 5).

**Rate.** The board sends a report when a key moves ~0.1 mm (most steps are 10 units; fast moves
skip to 11–16), and nothing while keys are still. During movement, reports come ~2 ms apart, up to
77 in 100 ms. About a fifth arrive bunched in the same millisecond, likely Chrome delivering a batch.

**Several keys at once work.** With Q and W both pressed, their reports interleave report by
report. There is no single watched key and no switching cost, which was the main way this could
have failed.

**Open points:**

- Resolution is ~35 steps per key, which is coarse but fine for throttle and rudder. Smoothing
  would help.
- **Keys keep typing while streaming is on.** A second capture logged `keydown`/`keyup` events
  next to the depth reports: in simulation mode, each key sent its normal keystroke alongside its
  depth reports. A text box on the app's page stayed empty, so the app swallows the keystrokes on its
  own page, but the board still sends them. The game will see both a key press and an axis, so the
  gamepad keys need to be unbound or moved out of the way (see the plan below).
- **Streaming stays on when the host goes away.** Test: simulation mode on, the page's send methods
  stubbed out so it couldn't send "off", tab closed. A fresh tab that only listened, without
  entering simulation mode or sending any command, got 661 depth reports in 26 s. So the board
  keeps streaming until it gets "off". fun60ctl must send "off" on every exit, including Ctrl+C,
  and should send "off" on start before "on", to clean up after a crash. Not checked: whether
  unplugging the board clears it.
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
