package main

import (
	"fmt"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
)

// mediaLayer is the Fn layer that fnmedia writes (0-based). Every actuation
// layer shares the Fn layers, so the first one keeps F1-F12 for Windows.
const mediaLayer = 1

// mediaBinds are the top-row keys whose Fn action differs between the stock
// Windows and Mac tables. The media actions are the Mac table's own bytes.
// 5 and 6 are left out because they send F5 and F6 in both.
var mediaBinds = []struct {
	name  string
	fkey  byte // HID usage of the stock Windows action
	media proto.Action
}{
	{"1", 0x3A, proto.Action{3, 0, 0x70, 0}},       // brightness down
	{"2", 0x3B, proto.Action{3, 0, 0x6F, 0}},       // brightness up
	{"3", 0x3C, proto.Action{0, 0, 0xE0, 0x52}},    // Ctrl+Up: Mission Control
	{"4", 0x3D, proto.Action{0x12, 0, 0xE3, 0x2C}}, // Cmd+Space: Spotlight
	{"7", 0x40, proto.Action{3, 0, 0xB6, 0}},       // previous track
	{"8", 0x41, proto.Action{3, 0, 0xCD, 0}},       // play/pause
	{"9", 0x42, proto.Action{3, 0, 0xB5, 0}},       // next track
	{"0", 0x43, proto.Action{3, 0, 0xE2, 0}},       // mute
	{"minus", 0x44, proto.Action{3, 0, 0xEA, 0}},   // volume down
	{"equal", 0x45, proto.Action{3, 0, 0xE9, 0}},   // volume up
}

// cmdFnMedia puts the Mac media actions on the top row of Fn layer 2, or the
// stock F-keys when on is false. It looks at every key before it writes any,
// and never replaces an action that is neither of the two.
func cmdFnMedia(b board, on bool) error {
	if err := checkModel(b); err != nil {
		return err
	}
	var todo []fnSlot
	for _, m := range mediaBinds {
		key, err := pad.ParseKey(m.name)
		if err != nil {
			return err
		}
		got, err := b.readFnKey(mediaLayer, key)
		if err != nil {
			return err
		}
		u, plain := proto.KeyUsage(got)
		isFKey := plain && u == m.fkey
		if !isFKey && got != m.media {
			return fmt.Errorf("fn+%s on Fn layer %d does something else (% X); reset it in the vendor app first. Nothing was changed",
				m.name, mediaLayer+1, got)
		}
		switch {
		case on && isFKey:
			todo = append(todo, fnSlot{mediaLayer, key, m.name, m.media})
		case !on && !isFKey:
			// Stock keys hold the usage in byte 2.
			todo = append(todo, fnSlot{mediaLayer, key, m.name, proto.Action{0, 0, m.fkey, 0}})
		}
	}
	for _, s := range todo {
		if err := b.writeFnSlot(s); err != nil {
			return err
		}
	}
	state := "done"
	if len(todo) == 0 {
		state = "already set"
	}
	what := "media keys"
	if !on {
		what = "F-keys"
	}
	fmt.Printf("%s: %s on Fn + top row, Fn layer %d (Fn+RAlt switches Fn layers)\n", state, what, mediaLayer+1)
	return nil
}
