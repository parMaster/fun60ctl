---
worth: later
where: internal/pad/config.go:135
added: 2026-12-16
---
# KSP doesn't take the throttle trigger as an axis

In Kerbal Space Program, `gamepad` with `examples/pilot.conf` flies fine on the sticks, but KSP's input
settings don't pick up the throttle: the right trigger, driven by right Shift / right Ctrl
(`right_trigger = throttle rshift rctrl`). KSP's own keyboard throttle works, with the same up/down
behavior, but without the depth sensitivity.

Likely cause: the throttle lives on a trigger. Xbox 360 triggers are odd outside XInput: DirectInput
merges both into one shared axis, and some games list trigger axes poorly or not at all. Sticks bind
everywhere.

Possible fix: let a throttle drive a stick axis too, for example `right_y = throttle rshift rctrl`.
Today `parseTrigger` allows `throttle` on triggers only, and `Mapper.Update` scales it to 0..255. On a
stick it would need a range choice: 0..+32767 (half the axis), or −32767..+32767 (full travel, center =
50%).

The unknown that settles `worth`: does KSP bind a stick axis as its throttle? Test it with today's build
and no code change. Put `right_y = rctrl rshift` in the config, then bind KSP's throttle axis to the
right stick Y. That's depth-based, not a holding throttle, but it shows whether KSP accepts the axis.
Also check whether KSP sees the left trigger (Space, brakes) at all. MSFS may well bind the trigger
fine, so try it there too before changing code for one game.
