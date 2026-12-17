# fun60ctl

Switch the actuation layer (the 4 sets of magnetic-switch settings) on a MonsGeek FUN60 Pro from the command line.
The stock firmware dropped the Fn+F/G/H/J shortcut. `fun60ctl fnkeys` puts it back on the keyboard itself, with no flashing.
The command line does the same switch over the cable in about 160 ms, or over the 2.4 GHz dongle in about 250 ms.
It can also bring back your custom lighting layers after Fn+Enter has switched the board to the built-in lighting modes.
On Windows, it can turn how deep you press keys into a virtual Xbox 360 pad, for analog stick, rudder, throttle and brakes in a flight sim.
A hotkey tool like Karabiner or PowerToys can call it.

It talks to the stock firmware. Nothing gets flashed.

## Commands

```
fun60ctl info               # VID:PID, wired/dongle, dev_id, firmware
fun60ctl actuation          # print the active actuation layer (1-4)
fun60ctl actuation <1-4>    # switch to that layer
fun60ctl actuation next     # switch to the next layer, wrapping 4 -> 1
fun60ctl light              # print the active lighting: "custom 1-5" or "built-in mode N"
fun60ctl light <1-5>        # select that custom lighting layer
fun60ctl light next         # select the next custom layer, wrapping 5 -> 1; from a built-in mode, custom 1
fun60ctl fnkeys             # put the Fn+F/G/H/J shortcuts for layers 1-4 back on the keyboard (cable only)
fun60ctl keys               # print each key's code, name and depth as you press it (cable only)
fun60ctl gamepad <config>   # key depth as a virtual Xbox 360 pad (Windows, cable only)
```

Flags: `-v` prints HID interfaces, raw reports and timings. `-dongle` forces the 2.4 GHz dongle. `-force` skips the FUN60 Pro `dev_id` check.

## Get Fn+F/G/H/J back

The manual promises Fn+F/G/H/J for actuation layers 1–4. Recent stock firmware still knows the action, but leaves those keys empty, and the vendor app doesn't offer it.
Connect the cable, close the vendor app, and run this once:

```
fun60ctl fnkeys
```

```
Fn+F → layer 1
Fn+G → layer 2
Fn+H → layer 3
Fn+J → layer 4
```

- The keyboard does the switch itself, so it needs no software on the computer afterwards.
- It writes both Fn layers, and changes only these four keys. If one of them already does something else, it stops and changes nothing.
- The vendor app then shows the keys as "Switch to Profile 1" to "4". Profile is its name for an actuation layer.
- If a reset or a firmware update clears the keys, run it again.
- It writes the Fn layers of the physical switch's Win position. The Mac position seems to have its own, which it leaves alone.

### Without installing anything

The vendor app's page can already talk to the keyboard, so its console can do the same job:

1. Connect the cable, open [app.monsgeek.com](https://app.monsgeek.com) in Chrome, and connect the keyboard there.
2. Press F12 and open Console.
3. Paste the code below and press Enter. If Chrome blocks the paste, type `allow pasting` first.

`Promise {<pending>}` means it's still running. It ends with a line that says what it wrote. Like `fnkeys`, it fills only empty keys, and only on a FUN60 Pro.

<details>
<summary>The code</summary>

```js
(async () => {
  console.log("fnkeys: checking the keyboard, this can take 10 seconds...");
  const sleep = ms => new Promise(r => setTimeout(r, ms));
  const dev = (await navigator.hid.getDevices()).find(d =>
    d.vendorId === 0x3151 && d.productId === 0x5030 &&
    d.collections.some(c => c.usagePage === 0xFFFF && c.usage === 2));
  if (!dev) throw Error("no keyboard: plug in the cable and connect it in the app first");
  if (!dev.opened) await dev.open();
  const send = async (head, body = []) => {
    const f = new Uint8Array(64);
    f.set(head);
    f[7] = 0xFF - head.reduce((a, b) => a + b, 0);
    f.set(body, 8);
    await dev.sendFeatureReport(0, f);
  };
  const ask = async head => {
    await send(head);
    await sleep(60);
    const v = await dev.receiveFeatureReport(0);
    return [...new Uint8Array(v.buffer, v.byteOffset, v.byteLength)];
  };
  const info = await ask([0x8F]);
  const skip = info[0] === 0x8F ? 0 : 1; // some systems keep the report ID in front
  const id = info[skip + 1] | info[skip + 2] << 8;
  if (info[skip] !== 0x8F || ![2304, 2305, 2464, 2600, 2785].includes(id)) throw Error("not a FUN60 Pro, or no clear answer; nothing written");
  const read = async (layer, key) => {
    for (let i = 0, last; i < 10; i++) { // the same answer twice in a row is a fresh one
      const p = (await ask([0x90, 0, layer, 0xFF, key >> 4])).slice(skip, skip + 64);
      if (p.length === 64 && String(p) === last) return String(p.slice(key % 16 * 4, key % 16 * 4 + 4));
      last = String(p);
    }
    throw Error("unclear answers from the keyboard; try again");
  };
  const todo = [];
  for (const layer of [0, 1]) for (const [i, key] of [0x1B, 0x21, 0x27, 0x2D].entries()) {
    const want = [8, 0, 4, i], got = await read(layer, key);
    if (got === String(want)) continue;
    if (got !== "0,0,0,0") throw Error(`Fn+${"FGHJ"[i]} on Fn layer ${layer + 1} already does something else; nothing written`);
    todo.push([layer, key, want]);
  }
  for (const [layer, key, want] of todo) {
    await send([0x10, 0, layer, key], want);
    await sleep(250);
    if (await read(layer, key) !== String(want)) throw Error("a write didn't stick; stopped");
  }
  console.log(todo.length ? `Done: wrote ${todo.length} keys. Fn+F/G/H/J switch to layers 1-4.` : "Fn+F/G/H/J were already set; nothing written.");
})().catch(e => console.error("fnkeys:", e.message));
```

</details>

## The three kinds of layers

The board has three separate sets of layers. You edit all of them in the vendor app, [app.monsgeek.com](https://app.monsgeek.com), in Chrome.

| Layers | What they hold | How to switch |
|---|---|---|
| 4 actuation layers | everything in the app's Configuration tab: Remap (what each key types, not the Fn shortcuts), the magnetic switch settings, and other settings such as the polling rate | `fun60ctl actuation <1-4>`, or Fn+F/G/H/J after `fun60ctl fnkeys` |
| 2 Fn layers | what Fn+key does | RAlt+Space cycles them |
| 5 custom lighting layers | your own lighting | Fn+/ cycles them, or `fun60ctl light <1-5>` |

Fn+Enter switches from the custom lighting layers to the built-in lighting modes, and no key switches back. `light <1-5>` does.

### Switch between Windows and Mac without the physical switch

Each actuation layer has its own Remap, so one layer can hold the Mac key order:

1. In the app's Configuration tab, pick layer 4.
2. In Remap, set the left Win key to Alt, and the left Alt key to Win.
3. Run `fun60ctl fnkeys` once. Then Fn+J gives the Mac order, and Fn+F the Windows order.

Leave the physical switch where it is. The layer's magnetic switch settings change along with the keys, so set layer 4's to what you want on the Mac. The Fn shortcuts don't change.

## Install

With Go installed:

```
go install github.com/parMaster/fun60ctl@latest
```

The binary lands in `$(go env GOPATH)/bin`, usually `~/go/bin`.
go-hid uses cgo, so this needs a C compiler. On macOS, run `xcode-select --install` once if you don't have one.

Without Go, download a binary from [Releases](https://github.com/parMaster/fun60ctl/releases): macOS arm64 and amd64, Windows amd64.
The macOS binaries are unsigned, so Gatekeeper blocks the first run. Clear the quarantine flag and make the file executable:

```
xattr -d com.apple.quarantine fun60ctl-darwin-arm64
chmod +x fun60ctl-darwin-arm64
```

On Windows, rename `fun60ctl-windows-amd64.exe` to `fun60ctl.exe` and put it somewhere stable, for example `C:\Tools\fun60ctl.exe`.

## Hotkeys with Karabiner

This [Karabiner-Elements](https://karabiner-elements.pqrs.org/) rule maps ctrl+opt+1..4 to the four layers.
Karabiner runs `shell_command` with a minimal PATH, so use the binary's full path.
Add it under `complex_modifications.rules` in `~/.config/karabiner/karabiner.json`:

A rule for `light <1-5>` looks the same, with the command swapped.

```json
{
  "description": "Ctrl + Opt + {1, 2, 3, 4} = FUN60 actuation layer 1-4",
  "manipulators": [
    { "type": "basic", "from": { "key_code": "1", "modifiers": { "mandatory": ["control", "option"] } }, "to": [{ "shell_command": "/Users/<you>/go/bin/fun60ctl actuation 1" }] },
    { "type": "basic", "from": { "key_code": "2", "modifiers": { "mandatory": ["control", "option"] } }, "to": [{ "shell_command": "/Users/<you>/go/bin/fun60ctl actuation 2" }] },
    { "type": "basic", "from": { "key_code": "3", "modifiers": { "mandatory": ["control", "option"] } }, "to": [{ "shell_command": "/Users/<you>/go/bin/fun60ctl actuation 3" }] },
    { "type": "basic", "from": { "key_code": "4", "modifiers": { "mandatory": ["control", "option"] } }, "to": [{ "shell_command": "/Users/<you>/go/bin/fun60ctl actuation 4" }] }
  ]
}
```

## Hotkeys with PowerToys

On Windows, [PowerToys](https://learn.microsoft.com/windows/powertoys/) Keyboard Manager can run `fun60ctl.exe` from a shortcut.
Open Keyboard Manager → Remap a shortcut, and add one row per layer:

| Shortcut | Action | Program | Arguments |
|---|---|---|---|
| Ctrl + Alt + 1 | Run program | `C:\Tools\fun60ctl.exe` | `actuation 1` |
| Ctrl + Alt + 2 | Run program | `C:\Tools\fun60ctl.exe` | `actuation 2` |
| Ctrl + Alt + 3 | Run program | `C:\Tools\fun60ctl.exe` | `actuation 3` |
| Ctrl + Alt + 4 | Run program | `C:\Tools\fun60ctl.exe` | `actuation 4` |

Set "Visibility of app's window" to Hidden, or a console window flashes on every switch.
Use the full path to the `.exe`. Shortcuts for `light <1-5>` work the same way.

## Analog keys as a gamepad (Windows)

`fun60ctl gamepad <config>` reads how deep each key is pressed and feeds a virtual Xbox 360 pad.
Games see the pad like a real one, with analog sticks, triggers and every button.
It works over the USB cable only, because the board streams key depth only there.

1. Install the [ViGEmBus](https://github.com/nefarius/ViGEmBus/releases) driver once. It's the driver that provides the virtual pad.
2. Write a config, or start from an example: [`examples/msfs.conf`](examples/msfs.conf) for Microsoft Flight Simulator, [`examples/ksp.conf`](examples/ksp.conf) for Kerbal Space Program, or [`examples/full.conf`](examples/full.conf), which lists every control and option to cut down to what you need.
3. Run `fun60ctl gamepad full.conf` and leave it running. Ctrl+C or closing the window stops it.

The live lines in `full.conf` fly a plane like a sidestick:

| Keys | Airplane | Pad output |
|---|---|---|
| A / D | roll | left stick X |
| W / S | pitch (W = nose down) | left stick Y |
| Q / E | rudder | right stick X |
| right Shift / right Ctrl | throttle up / down | right stick Y |
| Space | brakes | left trigger |

The example also lists every other pad control, commented out: the right stick's Y axis, the other trigger forms, the buttons and the D-pad.
Uncomment the ones you need and pick your keys.

```
left_x  = a d          # a key pair is one axis: negative key, positive key
left_y  = s w
right_x = q e
left_trigger  = space                          # press depth sets the trigger
right_y = throttle rshift rctrl rate=25        # up key, down key, % per second at a full press
deadzone = 0.2         # mm of travel ignored at the top
full     = 3.4         # mm where an output reaches 100%
curve    = 1.0         # output = input^curve
```

- Outputs: `left_x`, `left_y`, `right_x`, `right_y` take two keys. `left_trigger`, `right_trigger` take one key. Any of them can instead be `throttle <up> <down> [rate=N]`. Unmapped outputs stay at zero.
- `max=N` at the end of any axis line sets its output at a full press, in percent: `left_x = a d max=60` gives 60% at a full press and, with `curve = 1`, 30% at half travel. `curve` shapes the slope, `max` scales all of it. On a throttle, `max` is where it stops.
- `follow=N` on a stick axis or a direct trigger makes it follow the key at most N% of full travel per second, like a stick with some weight. The key sets a target and the axis glides there, and back to rest when you let go. `follow=200` takes half a second from center to full, and small corrections still arrive quickly. Without it the axis is instant. A throttle moves at its `rate=` instead.
- `game_deadzone = N` skips the dead zone a game puts around a stick's center, N percent of half the axis. With it, a light press moves the game's axis a little instead of nothing, and a stick throttle has no dead band at 50%. MSFS ignores about 26.5% on the right stick, the value Windows recommends; set `game_deadzone = 26.5` there.
- Buttons take one key: `button_a`, `button_b`, `button_x`, `button_y`, `button_lb`, `button_rb`, `button_back`, `button_start`, `button_guide`, `button_lstick`, `button_rstick` (stick clicks), and `dpad_up`, `dpad_down`, `dpad_left`, `dpad_right`. A button goes down when the key passes `press` mm (default 1.0), and lets go 0.1 mm above that, so it doesn't flicker at the edge.
- A throttle holds its value. A light press moves it slowly, a full press at `rate` percent per second. It starts at 0. On a stick axis it covers the whole axis, from the bottom (0%) to the top (100%), which suits a full-range throttle axis like "Throttle axis" in MSFS. On a trigger it covers the trigger, which such an axis reads as only its upper half.
- Keys are names (`a`, `space`, `rshift`) or codes (`0x29`). Run `fun60ctl keys` and press a key to see its code and name. Names for keys other than Tab, Q W E R T Y, A S D F, Space, left Alt, right Shift and right Ctrl are inferred from the key matrix, so check them with `keys` before you rely on them.
- The keys still type while the pad runs. In the game, unbind them from their keyboard actions and bind only the pad axes. Shift and Ctrl are modifiers, so Shift+A reaches the game while you hold the throttle key.

Use one config per game, like the examples.

In MSFS, use `type = ds4`. MSFS cuts a band out of the middle of every Xbox stick axis and sends 50% there, so a throttle on an Xbox stick skips 40–60%. It reads a DualShock 4 as raw axes. [`examples/msfs.conf`](examples/msfs.conf) is set up this way, with the bindings to make in MSFS.

The config reloads while `gamepad` runs: save the file and the new mapping takes over, with the pads still plugged in, so the game never sees a pad disconnect. A config with an error is reported and the last good one keeps running. Adding or removing a pad, or changing its `type`, needs a restart.

### More than one pad

One pad has 4 stick axes and 2 triggers. When a game needs more axes, one config can drive up to 4 pads, each under a `[pad N]` header:

```
curve = 1.0            # above the first header: shared by every pad

[pad 1]                # rotation
left_y  = s w          # pitch
left_x  = a d          # yaw
right_x = q e          # roll

[pad 2]                # translation
type    = ds4          # a DualShock 4, so games can tell it from pad 1
left_x  = j l
left_y  = k i
right_y = h y
curve   = 1.6          # pad 2 only
```

- Lines above the first header map pad 1, so a config without headers is one pad, as before.
- Settings above the first header are where every pad starts. A setting under a header changes that pad only.
- Pads are numbered from 1 with no gaps, and each pad maps at least one control. The limit is 4, because Windows has 4 controller slots, and real pads take slots too.
- A key can drive controls on several pads.
- The game sees separate controllers, plugged in in order.
- `type` picks the kind of pad: `xbox360` (the default) or `ds4`, a DualShock 4. Both take the same controls, named in Xbox terms: on a DS4, `button_a` is cross, `button_lb` is L1, `button_back` is Share, `button_start` is Options, `button_guide` is PS.
- Some games tell joysticks apart only by name, and every Xbox 360 pad is named "Controller (XBOX 360 For Windows)", so two of them look like one pad. Kerbal Space Program is one of these games. There, make the second pad `type = ds4`; games name it "Wireless Controller".
- [`examples/ksp.conf`](examples/ksp.conf) is this layout for KSP: pad 1 turns the craft, pad 2 moves it for docking. Start fun60ctl before KSP, so KSP finds both pads.

If a Steam game moves in full steps, as if the keys were pressed instead of the axes:

- Turn off Steam Input for that game: right-click it in Steam → Properties → Controller → "Disable Steam Input". Otherwise Steam can turn the pad back into key presses.
- In the game, clear the keyboard bindings of every key the config uses, and keep only the axis bindings.

Tested in Kerbal Space Program with both of these done.

## Build from source

macOS (go-hid bundles hidapi, so nothing else is needed):

```
go build -o fun60ctl .
```

Windows, cross-compiled from macOS. go-hid uses cgo, so it needs a C cross-compiler, for example zig:

```
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" go build -o fun60ctl.exe .
```

## How it works

```
enumerate HID (VID 0x3151)
  → PID 0x5030 (wired) or 0x5026 (dongle), usage page 0xFFFF, usage 2
  → GET_INFOR 0x8F → dev_id must be a FUN60 Pro (2304, 2305, 2464, 2600, 2785)
  → SET_PROFILE 0x04 <layer 0-3>
  → GET_PROFILE 0x84 → confirm the new layer
```

Each report is 64 bytes, sent as a HID feature report with report ID 0.
Bytes 0..7 must sum to 0xFF, and the checksum goes in byte 7.
The board needs about 50 ms before its reply is ready.

Over the dongle, a read takes one more step. After the command, `fun60ctl` sends `FC` (no checksum). That makes the dongle fetch the keyboard's reply over the radio, and the next `GET_REPORT` returns it about 20 ms later:

```
wired:   cmd → 50 ms → GET_REPORT = reply
dongle:  cmd → 50 ms → FC → 20 ms → GET_REPORT = reply, or zeros → repeat FC
```

### Lighting

`GET_LED` (`0x87`) returns 7 params, and `SET_LED` (`0x07`) writes them back:

```
[mode] [speed] [brightness] [options] [R] [G] [B]
```

`SET_LED` fills bytes 1..7, so its checksum goes in byte 8: bytes 0..8 sum to 0xFF.

| State | Reply after `87` |
|---|---|
| custom layer 1 | `0D 04 04 00 00 C8 C8` |
| custom layer 2 | `0D 04 04 10 00 C8 C8` |
| built-in "Always on" | `01 02 04 06 FA FF FA` |
| built-in "Stars twinkle" | `06 02 04 07 FA FF FA` |

- Mode `0x0D` shows a custom layer, and the high nibble of options is the layer, 0-based. Other modes are built-in effects.
- In a built-in mode, the reply shows that mode's speed, options and color.
- `light <n>` reads the params, sets the mode to `0D` and the layer nibble to `n−1`, and writes the rest back unchanged. A custom layer keeps its own look, even when the other bytes came from a built-in mode. Over the dongle, the write gets no reply, so `fun60ctl` confirms it the same way as an actuation switch.

### Fn keys

`GET_FN` (`0x90`) reads a Fn layer, and `SET_FN` (`0x10`) writes one key of it:

```
90 <os> <fn layer> FF <page 0-7>           → 64 bytes: 16 keys × 4 bytes, no opcode echo
10 <os> <fn layer> <key> 00 00 00 <sum>  <4-byte action>
```

- `os` is 0 for Windows and 1 for Mac. The key is its matrix position, as in the depth reports below.
- The action `08 00 04 <layer 0-3>` switches the actuation layer. `00 00 00 00` is an empty key.
- `GET_KEYMATRIX` (`8A <layer 0-3> FF <page> 00`) reads each actuation layer's Remap in the same format.
- The action codes come from [monsgeek-akko-linux](https://github.com/echtzeit-solutions/monsgeek-akko-linux).

### Key depth

`1B 01` turns depth streaming on, `1B 00` turns it off. Both are normal feature-report frames on the vendor interface.
While it's on, the board pushes input report ID 5 every time a key moves about 0.1 mm. It arrives on interface 1, in the vendor collection with usage 1 (page `0xFFFF`; on Windows `MI_01&Col05`):

```
[05] 1B <depth lo> <depth hi> <key> 00 …
```

- Depth is in 0.01 mm: 0 at rest, about 3.65 mm at the bottom. A release ends with a report of 0.
- The key is its matrix position, `column × 6 + row`, with row 1 the number row. Q is `0x08`, Space `0x29`.
- Several keys stream at once, with their reports interleaved. Nothing arrives while keys are still.
- Typing keeps working while streaming is on.
- The board keeps streaming after the host goes away, until it gets `1B 00`. `keys` and `gamepad` send `1B 00` before `1B 01` on start, and `1B 00` on exit.
- Report ID 5 also carries the layer announcement `0F <layer>`, so only reports starting with `1B` are depth.
- The vendor web app's "simulation" mode uses this stream. It's offered over the cable only.

The virtual pad comes from the ViGEmBus driver. `fun60ctl` talks to it directly with `DeviceIoControl`, the same IOCTLs [ViGEmClient](https://github.com/nefarius/ViGEmClient) uses, so no DLL is needed.

## Hardware results

Tested on a FUN60 Pro, `dev_id` 2785, firmware v407, on macOS. The table shows macOS timings.

On Windows, every command works over the cable and the dongle, and the PowerToys shortcuts work. `info` took ~60 ms wired and ~125 ms over the dongle, `actuation 2` ~250 ms and `light 1` ~330 ms over the dongle.

| Test | Wired | 2.4 GHz dongle |
|---|---|---|
| `info` | works, ~60 ms | works, ~75–220 ms |
| `actuation` (read) | works, ~60 ms | works, ~75–300 ms |
| `actuation <n>` | works, ~160 ms, confirmed by read-back | works, ~210–360 ms, confirmed by read-back |
| `actuation next` | works | works, ~290–360 ms |
| `light` (read) | works, ~70 ms | works, ~90 ms |
| `light <n>`, `light next` | works, ~220 ms, confirmed by read-back | works, ~290 ms, confirmed by read-back |

- `SET_PROFILE` (`0x04`) is the actuation layer. Layer 2 was set to 0.55 mm in the vendor app. After `actuation 2`, keys triggered at 0.55 mm and the app showed layer 2 active.
- Fn+F/G/H/J switch layers 1–4 once the keys are written to the Fn layers. Firmware v407 ships them empty.
- The key map is stored per actuation layer too. With Win and Alt swapped in the app on layer 4 only, `actuation 4` and `actuation 1` switch between the two orders.
- The OS mode can't be set from software over the cable. `GET_KBOPTION` (`0x89`) returns it in byte 1 (0 = Windows, 1 = Mac). `SET_KBOPTION` (`0x09`) with 1 there is echoed, but the board still reports 0 about 0.1 s later. [monsgeek-akko-linux](https://github.com/echtzeit-solutions/monsgeek-akko-linux) notes the same on another board. The manual's Fn+O shortcut does nothing on this one.
- The backlight blinks once on a switch, the same as a switch from the app.
- The dongle shows up as PID `0x5026` ("MonsGeek 2.4G Wireless Keyboard"), not the `0x5038` in ry5088-flasher's hardware notes. It has its own vendor interface (page `0xFFFF`, usage 2).
- Writes pass through the dongle unchanged. The vendor app sends the same `04 <layer>` frame over the dongle as over the cable.
- Without `FC`, the dongle answers `GET_REPORT` with its own status frame, for example `00 64 64 00 01 01 01 7B`, or with the previous reply. The second byte (`0x64` = 100) is probably the battery level.
- The keyboard never relays a reply to a write over the dongle. So `fun60ctl` confirms it with a read (`GET_PROFILE` or `GET_LED`), repeated until the board reports the new state. A frame sent right after the write replaces it in the dongle before it goes out, so the read-back waits 50 ms first.
- A `GET_PROFILE` reply for layer 1 is byte for byte the request (`84 00 … 7B`), because the layer byte is `00`. It is still a real reply: on layer 2 it comes back as `84 01 …`.
- The radio link varies. Back-to-back reads usually take ~75 ms. With a poor link or right after the board has been idle, a reply can take up to a second or get lost. When no reply arrives within 1 s, `fun60ctl` says the keyboard didn't answer. A sleeping board doesn't answer until you press a key.
- The vendor app polls the dongle status every 2 s with an `F7` frame (no checksum). Before a switch it sends `FE 40` (no checksum). The keyboard announces a new layer with input report ID 5: `0F <layer 0-3>`. `fun60ctl` uses none of these.
- The `FC` step was found by capturing the vendor web app ([app.monsgeek.com](https://app.monsgeek.com)) in Chrome. A DevTools snippet wrapped `HIDDevice.sendFeatureReport` and `receiveFeatureReport` to log every frame while the app loaded a config.

- On Windows the vendor config interface is its own device (`MI_02`, page `0xFFFF`, usage 2), on the cable and on the dongle. Interface 1 also has a page `0xFFFF` collection, but with usage 1, so `openBoard` skips it. Windows hidapi returns the report ID as the first byte of a read (`00 8F …`); the reply parser handles both layouts.

### Bluetooth isn't supported

Over Bluetooth the board shows up as `3151:5027`. Its vendor collection is on page `0xFF55` and uses report ID 6 as input and output reports, not feature reports. `fun60ctl` doesn't speak that.

On macOS there's a second problem. The vendor collection shares one HID device with the keyboard. Opening it needs the Input Monitoring permission. And when Karabiner modifies the board, it seizes that device, so no other program can open it.

## Credits

The frame format, the `GET_INFOR` layout and the FUN60 Pro `dev_id` list come from [ry5088-flasher](https://github.com/dot-agi/ry5088-flasher), which documents the RY5088 vendor protocol.

## License

MIT, see [LICENSE](LICENSE).
