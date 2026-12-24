package main

import (
	"strings"
	"testing"

	hid "github.com/sstallion/go-hid"

	"github.com/parMaster/fun60ctl/internal/proto"
)

// fakeFn mimics a board with two Fn layers of 128 keys, over the cable or the
// dongle. Over the dongle a reply waits until FC fetches it.
type fakeFn struct {
	fn      [2][512]byte
	buf     []byte
	pending []byte
	dongle  bool
	bare    bool // the platform drops the report ID from replies
	stale   int  // how many Fn reads still return the previous reply
	ignore  bool // the board drops every write
	drop    int  // how many writes the radio loses
	writes  int
}

func (f *fakeFn) SendFeatureReport(p []byte) (int, error) {
	r := p[1:]
	out := make([]byte, proto.ReportLen)
	switch r[0] {
	case proto.OpGetInfo:
		copy(out, []byte{proto.OpGetInfo, 0xE1, 0x0A, 0, 0, 0, 0, 7, 4})
	case proto.OpGetFn:
		if f.stale > 0 {
			f.stale--
			return len(p), nil
		}
		copy(out, f.fn[r[2]][int(r[4])*proto.ReportLen:])
	case proto.OpSetFn:
		f.writes++
		if f.drop > 0 {
			f.drop--
		} else if !f.ignore {
			copy(f.fn[r[2]][int(r[3])*4:], r[8:12])
		}
		return len(p), nil
	case proto.OpFetchReply:
		f.buf = f.pending
		return len(p), nil
	}
	if f.dongle {
		f.pending = out
	} else {
		f.buf = out
	}
	return len(p), nil
}

func (f *fakeFn) GetFeatureReport(p []byte) (int, error) {
	if f.bare {
		return copy(p, f.buf), nil
	}
	p[0] = 0
	return 1 + copy(p[1:], f.buf), nil
}

func (f *fakeFn) Close() error { return nil }

func wiredBoard(f *fakeFn) board {
	return board{dev: f, info: hid.DeviceInfo{ProductID: pidWired}}
}

func fnDongleBoard(f *fakeFn) board {
	f.dongle = true
	return board{dev: f, info: hid.DeviceInfo{ProductID: dongleIDs[0]}}
}

// F G H J K, as measured on the board, and what each should do.
var fnWant = map[int][]byte{
	0x1B: {8, 0, 4, 0},
	0x21: {8, 0, 4, 1},
	0x27: {8, 0, 4, 2},
	0x2D: {8, 0, 4, 3},
	0x33: {0x0D, 6, 0, 0},
}

func TestFnKeysWritesOnlyItsKeys(t *testing.T) {
	for _, bare := range []bool{false, true} {
		f := &fakeFn{bare: bare, stale: 1}
		f.fn[0][0x15*4] = 0x0E // a neighbor, Fn+D
		want := f.fn
		for l := range want {
			for k, action := range fnWant {
				copy(want[l][k*4:], action)
			}
		}
		if err := cmdFnKeys(wiredBoard(f)); err != nil {
			t.Fatal(err)
		}
		if f.fn != want {
			t.Errorf("bare=%v: the Fn layers differ from the plan", bare)
		}
		if f.writes != 10 {
			t.Errorf("bare=%v: %d writes, want 10", bare, f.writes)
		}
		if err := cmdFnKeys(wiredBoard(f)); err != nil || f.writes != 10 {
			t.Errorf("bare=%v: second run: err %v, %d writes, want none", bare, err, f.writes-10)
		}
	}
}

func TestFnKeysKeepsOtherActions(t *testing.T) {
	f := &fakeFn{}
	copy(f.fn[1][0x33*4:], []byte{0, 0, 0x3A, 0}) // Fn+K types F1 on the last key checked
	err := cmdFnKeys(wiredBoard(f))
	if err == nil || !strings.Contains(err.Error(), "fn+k on Fn layer 2") {
		t.Errorf("err = %v, want one that names fn+k on Fn layer 2", err)
	}
	if f.writes != 0 {
		t.Errorf("%d writes, want none", f.writes)
	}
}

func TestFnKeysReportsIgnoredWrite(t *testing.T) {
	f := &fakeFn{ignore: true}
	if err := cmdFnKeys(wiredBoard(f)); err == nil || f.writes != 1 {
		t.Errorf("err = %v after %d writes, want an error after the first", err, f.writes)
	}
}

func TestFnKeysResendsDroppedWriteOverDongle(t *testing.T) {
	f := stockFn()
	f.drop = 1
	want := f.fn
	for l := range want {
		for k, action := range fnWant {
			copy(want[l][k*4:], action)
		}
	}
	if err := cmdFnKeys(fnDongleBoard(f)); err != nil {
		t.Fatal(err)
	}
	if f.fn != want {
		t.Error("the Fn layers differ from the plan")
	}
	if f.writes != 11 {
		t.Errorf("%d writes, want 10 and one resend", f.writes)
	}
}
