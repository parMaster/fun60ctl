package main

import (
	"strings"
	"testing"
)

// The top row's Fn actions, as read from a board: stock Windows, then Mac.
var topRow = map[int][2][]byte{
	0x07: {{0, 0, 0x3A, 0}, {3, 0, 0x70, 0}},
	0x0D: {{0, 0, 0x3B, 0}, {3, 0, 0x6F, 0}},
	0x13: {{0, 0, 0x3C, 0}, {0, 0, 0xE0, 0x52}},
	0x19: {{0, 0, 0x3D, 0}, {0x12, 0, 0xE3, 0x2C}},
	0x1F: {{0, 0, 0x3E, 0}, {0, 0, 0x3E, 0}},
	0x25: {{0, 0, 0x3F, 0}, {0, 0, 0x3F, 0}},
	0x2B: {{0, 0, 0x40, 0}, {3, 0, 0xB6, 0}},
	0x31: {{0, 0, 0x41, 0}, {3, 0, 0xCD, 0}},
	0x37: {{0, 0, 0x42, 0}, {3, 0, 0xB5, 0}},
	0x3D: {{0, 0, 0x43, 0}, {3, 0, 0xE2, 0}},
	0x43: {{0, 0, 0x44, 0}, {3, 0, 0xEA, 0}},
	0x49: {{0, 0, 0x45, 0}, {3, 0, 0xE9, 0}},
}

func stockFn() *fakeFn {
	f := &fakeFn{}
	for l := range f.fn {
		for k, a := range topRow {
			copy(f.fn[l][k*4:], a[0])
		}
	}
	return f
}

func TestFnMediaOnAndOff(t *testing.T) {
	f := stockFn()
	stock := f.fn
	media := f.fn
	for k, a := range topRow {
		copy(media[1][k*4:], a[1])
	}
	for _, step := range []struct {
		on     bool
		want   [2][512]byte
		writes int // total so far
	}{
		{true, media, 10},
		{true, media, 10},
		{false, stock, 20},
		{false, stock, 20},
	} {
		if err := cmdFnMedia(wiredBoard(f), step.on); err != nil {
			t.Fatal(err)
		}
		if f.fn != step.want {
			t.Errorf("on=%v: the Fn layers differ from the plan", step.on)
		}
		if f.writes != step.writes {
			t.Errorf("on=%v: %d writes in total, want %d", step.on, f.writes, step.writes)
		}
	}
}

func TestFnMediaKeepsOtherActions(t *testing.T) {
	for _, on := range []bool{true, false} {
		f := stockFn()
		copy(f.fn[1][0x49*4:], []byte{0, 0, 4, 0}) // Fn+= types A, on the last key checked
		err := cmdFnMedia(wiredBoard(f), on)
		if err == nil || !strings.Contains(err.Error(), "fn+equal on Fn layer 2") {
			t.Errorf("on=%v: err = %v, want one that names fn+equal on Fn layer 2", on, err)
		}
		if f.writes != 0 {
			t.Errorf("on=%v: %d writes, want none", on, f.writes)
		}
	}
}

func TestFnMediaResendsDroppedWriteOverDongle(t *testing.T) {
	f := stockFn()
	f.drop = 1
	want := f.fn
	for k, a := range topRow {
		copy(want[1][k*4:], a[1])
	}
	if err := cmdFnMedia(fnDongleBoard(f), true); err != nil {
		t.Fatal(err)
	}
	if f.fn != want {
		t.Error("the Fn layers differ from the plan")
	}
	if f.writes != 11 {
		t.Errorf("%d writes, want 10 and one resend", f.writes)
	}
}
