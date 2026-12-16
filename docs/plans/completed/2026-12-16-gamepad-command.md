# Analog keys as a virtual Xbox pad on Windows

**Goal:** `fun60ctl gamepad <config>` turns FUN60 Pro key depth into a virtual Xbox 360 pad on Windows, so a flight sim gets analog stick, rudder, throttle and brakes from the keyboard.

**Kind of change:** feature

## Intent

The board sends only on/off key presses, but it can stream each key's depth. The vendor app's simulation mode showed how (`docs/backlog/analog-gamepad-bridge.md`, "Capture results"). This adds a command that turns streaming on, maps keys to pad axes from a config file, and feeds a virtual Xbox 360 pad through the ViGEmBus driver. A `keys` helper prints key codes as you press them, so a config can use keys nobody has measured yet.

```
FUN60 cable ─┬─ MI_02 ffff:2 ← "1b 01" on / "1b 00" off
             └─ MI_01 ffff:1 → 05 1b <depth lo> <depth hi> <key>   (one report per ~0.1 mm change)
                    │
                    ▼
     fun60ctl: depths → mapping (dead zone, curve, throttle) → XUSB report
                    │
                    ▼
     ViGEmBus (\\?\ bus device, DeviceIoControl) → virtual Xbox 360 pad → game
```

The first layout, from the user, as a pilot sees it:

| Keys | Airplane | Pad output |
|---|---|---|
| A / D | roll | left stick X |
| W / S | pitch (W = nose down) | left stick Y (W = +Y) |
| Q / E | rudder | right stick X |
| right Shift / right Ctrl | throttle up / down at a rate | right trigger, holds its value |
| Space | brakes | left trigger |

## Decisions

- **fun60ctl talks to ViGEmBus directly**, with `golang.org/x/sys/windows` (`CM_Get_Device_Interface_List`, `CreateFile`, `DeviceIoControl`). The result is still one `.exe` that needs only the ViGEmBus driver installed. Dropped for now: shipping `ViGEmClient.dll` (no upstream prebuilt), and vJoy (a generic joystick, not an Xbox pad). We go back to these only if the direct route hits a wall.
- **The ViGEm code is its own package, with no cgo**, for example `internal/vigem`. Then `GOOS=windows go vet` and a `GOOS=windows` golangci-lint run can check it from the macOS CI runner, which can't cross-compile the cgo hidapi code. The package also has a stub for other systems, so no Windows-only code sits in package `main`, which can't be vetted for Windows from macOS.
- **The mapping logic doesn't depend on the platform.** Config parsing, key names, dead zone, curve, stick pairs and throttle integration all live in code that tests on macOS. Only the pad output is Windows-only. On other systems, `gamepad` fails with "gamepad needs Windows and the ViGEmBus driver".
- **The config is a small line-based text file, stdlib only.** It allows `#` comments, so users can annotate their layouts. One file per game gives several setups without extra work. The shape:

  ```
  left_x  = a d          # negative key, positive key; a key pair is one axis
  left_y  = s w
  right_x = q e
  left_trigger  = space
  right_trigger = throttle rshift rctrl rate=10   # % per second at a full press
  deadzone = 0.2         # mm of travel ignored at the top
  full     = 3.4         # mm where the output reaches 100%
  curve    = 1.0         # output = input^curve
  ```

  Keys are names (`a`, `space`, `rshift`) or raw codes (`0x29`). Unmapped pad outputs stay at zero. Bad lines fail at start with the line number.
- **A key pair on a stick is one axis:** value = depth(positive key) − depth(negative key). Both keys pressed fully cancel out to the center.
- **The throttle integrates over time, scaled by depth.** A light press moves it slowly, and a full press moves it at `rate` % per second. With no key down it holds its value. It starts at 0 on launch.
- **Key names come from a 60% ANSI table built on `code = column × 6 + row`.** That's confirmed on 11 keys. Right Shift, right Ctrl and the other untested keys are best guesses, so the `keys` command shows the name next to the code, and a wrong guess shows up right away.
- **New command `fun60ctl keys`:** it turns streaming on, prints `<code> <name> <mm>` when a key first goes down, and turns streaming off on exit. It's for finding codes, so it doesn't print every depth change.
- **Streaming is always cleaned up.** On start: "off", then "on", which clears a stream left on by a crash. On exit (Ctrl+C, closing the window, errors): "off", and the pad is unplugged. The board keeps streaming without "off" (backlog note, "Streaming stays on").
- **Cable only.** Simulation mode isn't offered over the dongle, so `gamepad` and `keys` refuse `-dongle` or a dongle-only connection with a clear message.
- **The `docs/backlog/analog-gamepad-bridge.md` item is folded in.** Its findings move to the README, and the item is deleted in the final commit.

## Constraints / out of scope

- New code and tests go into the existing file for the area. A new file is for a new unit (a type, a handler, a package), not for one more function or test case.
- `info`, `actuation` and `light` behave exactly as today, on the cable and the dongle.
- No buttons, no rumble or LED feedback from the pad, no DualShock 4 target.
- No switching configs while running, no stopping the keys from typing (the user unbinds them in the game), no macOS or Linux pad.

## Traps

- `openBoard` picks only page `0xFFFF` usage 2 (`main.go`, `openBoard`). The depth reports arrive on interface 1. On Windows that's a separate HID path per top-level collection: consumer `0x0C` usage 1, and `0xFFFF` usage 1. Which one delivers report ID 5 is not yet observed on Windows. Find out with `-v` first, and pick that one by page and usage, not by interface number.
- hidapi puts the report ID first in an input-report read buffer when the device uses numbered reports (`05 1b …`; go-hid `Device.ReadWithTimeout` doc). Parse with and without it, like `proto.Echoes`, to be safe.
- Report ID 5 also carries the layer announcement `0F <layer>` (README, "Hardware results"). Only `1b` reports are depth. Skip anything else, or an `actuation` switch mid-session reads as a depth value.
- The board sends nothing while keys are still. Throttle integration and pad updates must run on a timer (for example 100 Hz), not only when a report arrives. Otherwise a held throttle key stops moving the throttle.
- Several reports can arrive in the same millisecond (the capture shows about a fifth in bursts). Drain all pending reports before computing an output, rather than one per tick.
- ViGEmBus needs `IOCTL_VIGEM_CHECK_VERSION` with version 1 before anything else. A plugin needs a free serial number (the client tries 1, 2, … until one succeeds), then `IOCTL_VIGEM_WAIT_DEVICE_READY` for that serial. Reports sent before ready can fail. Older drivers reject the wait with `ERROR_INVALID_PARAMETER`, which the client treats as success (`ViGEmClient.cpp`, `vigem_target_add`).
- Struct sizes are fixed by the C headers (`BusShared.h`, `Common.h`): `VIGEM_PLUGIN_TARGET` 16 bytes (Size, SerialNo, TargetType=0 for Xbox 360, VendorId, ProductId), `XUSB_SUBMIT_REPORT` 20 bytes (Size, SerialNo, then `XUSB_REPORT`: buttons u16, left trigger u8, right trigger u8, then LX, LY, RX, RY as int16). Every struct's `Size` field must equal its own size. IOCTL codes are `CTL_CODE(FILE_DEVICE_BUS_EXTENDER, 0x801 + n, METHOD_BUFFERED, …)`, with the access bits per IOCTL as in `BusShared.h`.
- The official client opens the bus with `FILE_FLAG_OVERLAPPED`. A synchronous handle should also work, since we keep no pending requests, but `WAIT_DEVICE_READY` blocks until the pad is ready.
- Closing the window sends `CTRL_CLOSE_EVENT`. Go reports it as `syscall.SIGTERM`, and Windows kills the process a few seconds later. Handle `SIGTERM` as well as `os.Interrupt`, and send "off" first.
- The `device` interface in `main.go` has only feature-report methods. Depth reading needs `ReadWithTimeout`, so tests need their own fake reader.

## Definition of Done

- [x] `fun60ctl keys` prints code, name and depth when a key goes down, over the cable on Windows — proof: Q shows `0x08 q`, Space `0x29 space`, and the user reads off right Shift and right Ctrl. Done: on Windows, Q `0x08`, Space `0x29`, right Shift `0x4C`, right Ctrl `0x53`.
- [x] The key name table matches the board for the keys in the first layout — proof: `keys` shows the expected name for A, D, W, S, Q, E, right Shift, right Ctrl and Space. Any wrong guess is fixed in the table. Done: right Shift was wrong (column 13, really 12) and is fixed. A, D, W, S, E were measured in the vendor app capture.
- [x] Depth reports parse with and without the leading report ID, and a `0F` layer report is skipped — proof: a unit test with bytes from the capture (`1b 6c 01 08` → Q, 3.64 mm) and a `0F 01` report. Done: `TestParseDepth`.
- [x] The config parses the example above and rejects bad lines with the line number — proof: unit tests for a valid file, an unknown key, an unknown output and a bad number. Done: `TestParsePilotExample`, `TestParseConfigErrors`.
- [x] Stick pairs, dead zone, full point and curve give the right output — proof: table tests, including a centered stick when both keys are fully down, and full deflection at `full`. Done: `TestStickPair`, `TestCurve`, `TestTrigger`.
- [x] The throttle rises at `rate` %/s at a full press, slower at a partial one, and holds when released — proof: a unit test with a fake clock, plus on hardware the right trigger in the Windows "Set up USB game controllers" panel (`joy.cpl`) or a gamepad tester. Done: `TestThrottle`; on Windows `-v gamepad` logged the right trigger stepping 0 → 29 on right Shift (`0x4C`) and back down on right Ctrl.
- [x] `fun60ctl gamepad pilot.conf` shows a virtual Xbox 360 controller whose sticks and triggers follow the keys — proof: the user watches the axes move in a gamepad tester for each key in the first layout. Pad output confirmed in the `-v` log for every key in the layout (sticks ±32767, left trigger 0–255); the user confirmed it works, and Steam announced "Xbox 360 Controller connected".
- [x] Streaming stops and the pad disappears on Ctrl+C and on closing the console window — proof: after each, the vendor app's simulation mode starts from off (no `IN` reports before entering it), and the controller is gone from `joy.cpl`. Done: Steam announces the disconnect at once on Ctrl+C and on closing the window.
- [x] A crash leaves nothing that blocks the next run — proof: kill the process from Task Manager, then start `gamepad` again. It runs, and streaming stops on its next exit. Done: after killing it in Task Manager, Steam saw the pad go, and the next `gamepad` started normally.
- [x] Without ViGEmBus installed, `gamepad` fails with a message naming the driver — proof: the error text, checked by a unit test on the bus-not-found path, or on a PC without the driver. Done by unit test: `TestBusPath` returns `ErrNoBus`, whose text names the driver and where to get it.
- [x] `gamepad` and `keys` refuse the dongle with a clear message — proof: `-dongle gamepad pilot.conf` prints it. Done by unit test: `TestStreamDepthRefusesDongle`.
- [x] `info`, `actuation` and `light` are unchanged — proof: the existing tests pass, and `actuation next` works on the cable. Done: tests pass, and `actuation next` worked on Windows with the rc1 build.
- [x] The README documents `gamepad`, `keys`, the config format with the pilot example, ViGEmBus install, and the depth-streaming protocol under How it works — proof: the sections exist.
- [x] CI checks the Windows-only code — proof: `GOOS=windows go vet` and a `GOOS=windows` golangci-lint run on the ViGEm package both pass on the macOS runner. Both pass locally. The steps are in `ci.yml` (commit a2d2a82, by the user, since this session can't push workflow files). Both pass locally with v2.15.0; CI first runs them on the PR into `main`.
- [x] `docs/backlog/analog-gamepad-bridge.md` is removed — proof: `git rm` in the final commit.

- [x] ➕ `keys` prints one line per press when the key comes back up (`0x08  q  3.64 mm`), so the line can show the deepest point — proof: `TestKeyPressesPrintOnRelease`.
- [x] ➕ Depth is read from both interface 1 candidates (page `0x0C` and `0xFFFF`, usage 1). A candidate that fails to read is skipped, and the stream fails only when all do — proof: `TestDepthStreamSkipsLayerReportsAndFailedReaders`, `TestDepthStreamFailsWhenAllReadersFail`. On Windows, depth arrives on `MI_01&Col05` (page `0xFFFF`, usage 1), and `0x0C` stayed silent, so only the vendor collection is opened now.
- [x] ➕ Streaming sends off, on, then off on exit — proof: `TestStartStreamingSendsOffOnThenOff`.
- [x] ➕ `examples/pilot.conf` holds the pilot layout, and a test parses it so it stays valid.

- [x] ➕ Works in a game: Kerbal Space Program flies with the pad, after turning off Steam Input for KSP and clearing its keyboard bindings for the mapped keys. The README says both — proof: the user's test.

## Work order

1. Find which Windows HID path delivers report ID 5, then build `keys`, and check the key table on hardware.
2. Config and mapping, with unit tests.
3. ViGEm package, then `gamepad`, tested on hardware.

## Wrap-up

- [x] full test suite passes: `go test ./...`
- [x] linter passes: `golangci-lint run` (v2.15.0, as in CI)
- [x] each added file (`git status --porcelain`, `??` and `A`) is a new unit; move one more function or test that fits an existing file into that file
- [x] README.md / CLAUDE.md updated if behavior or patterns changed
- [x] move this plan to `docs/plans/completed/` (`mkdir -p docs/plans/completed && mv <plan> docs/plans/completed/`)
- [x] single commit: all changes + plan move

## Post-Completion

- Install ViGEmBus on the Windows PC (the last release from the nefarius/ViGEmBus GitHub releases).
- In the flight sim, bind the pad axes, and unbind A/D/W/S/Q/E, right Shift, right Ctrl and Space from their keyboard actions.
