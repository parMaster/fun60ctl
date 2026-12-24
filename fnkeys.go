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
		if err := b.writeFnSlot(s); err != nil {
			return err
		}
	}
	if len(missing) == 0 {
		fmt.Println("already set: Fn+F/G/H/J for layers 1-4, Fn+K for custom lighting")
		return nil
	}
	fmt.Println("done: Fn+F/G/H/J for layers 1-4, Fn+K for custom lighting")
	return nil
}

// writeFnSlot writes one Fn key and reads it back. Over the dongle it sends a
// write that didn't land again.
func (b board) writeFnSlot(s fnSlot) error {
	var got proto.Action
	for range writeAttempts(b) {
		if err := b.send(proto.SetFnKey(s.layer, s.key, s.want)); err != nil {
			return err
		}
		time.Sleep(fnWriteDelay)
		var err error
		if got, err = b.readFnKey(s.layer, s.key); err != nil {
			return fmt.Errorf("sent, but read-back failed: %w", err)
		}
		if got == s.want {
			return nil
		}
	}
	return fmt.Errorf("wrote fn+%s on Fn layer %d, but the board reports % X", s.name, s.layer+1, got)
}

// readFnKey reads the action of one key on a Fn layer.
func (b board) readFnKey(layer, key byte) (proto.Action, error) {
	frame, off := proto.GetFnPage(layer, key)
	return b.readAction(frame, off)
}

// readAction reads one key's action from a table page, of a Fn layer or of
// an actuation layer's Remap.
func (b board) readAction(frame [proto.ReportLen]byte, off int) (proto.Action, error) {
	skip, err := b.replySkip()
	if err != nil {
		return proto.Action{}, err
	}
	page, err := b.readPage(frame, skip)
	if err != nil {
		return proto.Action{}, err
	}
	return proto.Action(page[off : off+4]), nil
}

// replySkip tells whether this platform keeps the report ID in front of a
// reply. Table pages carry no opcode echo to show it, but GET_INFOR does.
func (b board) replySkip() (int, error) {
	info, err := b.transact(proto.GetInfo())
	if err != nil {
		return 0, err
	}
	if _, err := proto.ParseInfo(info); err != nil {
		return 0, err
	}
	if info[0] != proto.OpGetInfo {
		return 1, nil
	}
	return 0, nil
}

// readPage reads one 64-byte table page. The reply is bare table data with no
// opcode echo, so nothing in it tells a stale reply from a fresh one. Two equal
// reads in a row do: the second can't be older than the first request.
// Over the dongle, each read fetches the reply with FC. An early FC yields
// zeros, so an all-zero page counts as no reply yet. That rules out reading
// an all-empty page over the dongle, which a Remap page with keys never is.
func (b board) readPage(frame [proto.ReportLen]byte, skip int) ([]byte, error) {
	var last []byte
	for t0 := time.Now(); time.Since(t0) < replyTimeout; {
		if err := b.send(frame); err != nil {
			return nil, err
		}
		time.Sleep(replyDelay)
		if b.isDongle() {
			if err := b.send(proto.FetchReply()); err != nil {
				return nil, err
			}
			time.Sleep(fetchDelay)
		}
		in := make([]byte, 1+proto.ReportLen)
		n, err := b.receive(in)
		if err != nil {
			return nil, fmt.Errorf("read reply to 0x%02X: %w", frame[0], err)
		}
		page := in[:n]
		debugf("recv % X", page)
		if len(page) < skip+proto.ReportLen {
			return nil, fmt.Errorf("%w: table page is only %d bytes", proto.ErrBadReply, len(page))
		}
		page = page[skip : skip+proto.ReportLen]
		if b.isDongle() && bytes.Count(page, []byte{0}) == len(page) {
			continue
		}
		if bytes.Equal(page, last) {
			return page, nil
		}
		last = page
	}
	if b.isDongle() {
		return nil, errNoAnswer
	}
	return nil, errors.New("the board's key table reads differently each time; close the vendor app and try again")
}
