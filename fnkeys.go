package main

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
)

// fnBinds are the Fn shortcuts that fnkeys writes: the manual's keys for
// actuation layers 1..4, and K, our own pick, to leave the built-in lighting modes.
var fnBinds = []struct {
	name   string
	action proto.Action
}{
	{"f", proto.SwitchLayerAction(0)},
	{"g", proto.SwitchLayerAction(1)},
	{"h", proto.SwitchLayerAction(2)},
	{"j", proto.SwitchLayerAction(3)},
	{"k", proto.CustomLightAction},
}

// fnWriteDelay lets the board save one Fn key to its flash.
const fnWriteDelay = 250 * time.Millisecond

var errFnCable = errors.New("fnkeys works only over the USB cable; connect the cable and leave out -dongle")

// fnSlot is one key on one Fn layer, and the action it should hold.
type fnSlot struct {
	layer byte // 0-based Fn layer
	key   byte // matrix code
	name  string
	want  proto.Action
}

func fnSlots() ([]fnSlot, error) {
	var slots []fnSlot
	for layer := range byte(proto.FnLayerCount) {
		for _, b := range fnBinds {
			key, err := pad.ParseKey(b.name)
			if err != nil {
				return nil, err
			}
			slots = append(slots, fnSlot{layer, key, b.name, b.action})
		}
	}
	return slots, nil
}

// cmdFnKeys writes the fnBinds shortcuts to both Fn layers. It
// looks at every key before it writes any, and never replaces another action.
func cmdFnKeys(b board) error {
	if b.isDongle() {
		return errFnCable
	}
	if err := checkModel(b); err != nil {
		return err
	}
	slots, err := fnSlots()
	if err != nil {
		return err
	}
	var missing []fnSlot
	for _, s := range slots {
		got, err := b.readFnKey(s.layer, s.key)
		if err != nil {
			return err
		}
		switch got {
		case s.want:
		case proto.Action{}:
			missing = append(missing, s)
		default:
			return fmt.Errorf("fn+%s on Fn layer %d already does something else (% X); clear it in the vendor app first. Nothing was changed",
				s.name, s.layer+1, got)
		}
	}
	for _, s := range missing {
		if err := b.send(proto.SetFnKey(s.layer, s.key, s.want)); err != nil {
			return err
		}
		time.Sleep(fnWriteDelay)
		got, err := b.readFnKey(s.layer, s.key)
		if err != nil {
			return fmt.Errorf("sent, but read-back failed: %w", err)
		}
		if got != s.want {
			return fmt.Errorf("wrote fn+%s on Fn layer %d, but the board reports % X", s.name, s.layer+1, got)
		}
	}
	if len(missing) == 0 {
		fmt.Println("already set: Fn+F/G/H/J for layers 1-4, Fn+K for custom lighting")
		return nil
	}
	fmt.Println("done: Fn+F/G/H/J for layers 1-4, Fn+K for custom lighting")
	return nil
}

// readFnKey reads the action of one key on a Fn layer. The reply is bare table
// data with no opcode echo, so nothing in it tells a stale reply from a fresh
// one. Two equal reads in a row do: the second can't be older than the first request.
func (b board) readFnKey(layer, key byte) (proto.Action, error) {
	// GET_INFOR does echo its opcode, which shows whether this platform
	// keeps the report ID in front of the data.
	info, err := b.transact(proto.GetInfo())
	if err != nil {
		return proto.Action{}, err
	}
	if _, err := proto.ParseInfo(info); err != nil {
		return proto.Action{}, err
	}
	skip := 0
	if info[0] != proto.OpGetInfo {
		skip = 1
	}
	frame, off := proto.GetFnPage(layer, key)
	var last []byte
	for t0 := time.Now(); time.Since(t0) < replyTimeout; {
		if err := b.send(frame); err != nil {
			return proto.Action{}, err
		}
		time.Sleep(replyDelay)
		in := make([]byte, 1+proto.ReportLen)
		n, err := b.dev.GetFeatureReport(in)
		if err != nil {
			return proto.Action{}, fmt.Errorf("read reply to 0x%02X: %w", frame[0], err)
		}
		page := in[:n]
		debugf("recv % X", page)
		if len(page) < skip+proto.ReportLen {
			return proto.Action{}, fmt.Errorf("%w: Fn page is only %d bytes", proto.ErrBadReply, len(page))
		}
		page = page[skip : skip+proto.ReportLen]
		if bytes.Equal(page, last) {
			return proto.Action(page[off : off+4]), nil
		}
		last = page
	}
	return proto.Action{}, errors.New("the board's Fn keys read differently each time; close the vendor app and try again")
}
