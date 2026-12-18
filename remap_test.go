package main

import (
	"slices"
	"testing"

	hid "github.com/sstallion/go-hid"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
)

// fakeKeys mimics a FUN60 Pro with 4 actuation layers of 128 keys, over the
// cable or the dongle. Over the dongle a reply waits until FC fetches it.
type fakeKeys struct {
	keys    [proto.LayerCount][512]byte
	dongle  bool
	drop    int // how many writes the radio loses
	pending []byte
	buf     []byte
	writes  int
}

const ralt = 0x41

func (f *fakeKeys) SendFeatureReport(p []byte) (int, error) {
	r := p[1:]
	reply := make([]byte, proto.ReportLen)
	switch r[0] {
	case proto.OpGetInfo:
		copy(reply, []byte{proto.OpGetInfo, 0xE1, 0x0A, 0, 0, 0, 0, 7, 4})
	case proto.OpGetKeys:
		copy(reply, f.keys[r[1]][int(r[3])*proto.ReportLen:])
	case proto.OpSetKeys:
		f.writes++
		if f.drop > 0 {
			f.drop--
		} else {
			copy(f.keys[r[1]][int(r[2])*4:], r[8:12])
		}
		return len(p), nil
	case proto.OpFetchReply:
		f.buf = f.pending
		return len(p), nil
	default:
		return len(p), nil
	}
	if f.dongle {
		f.pending = reply
	} else {
		f.buf = reply
	}
	return len(p), nil
}

func (f *fakeKeys) GetFeatureReport(p []byte) (int, error) {
	p[0] = 0
	return 1 + copy(p[1:], f.buf), nil
}

func (f *fakeKeys) Close() error { return nil }

func (f *fakeKeys) board() board {
	pid := uint16(pidWired)
	if f.dongle {
		pid = dongleIDs[0]
	}
	return board{dev: f, info: hid.DeviceInfo{ProductID: pid}}
}

// stockKeys has RAlt sending Right Alt the way stock firmware stores it, and
// a neighbor on the same page that must stay as it is.
func stockKeys(dongle bool) *fakeKeys {
	f := &fakeKeys{dongle: dongle}
	copy(f.keys[3][ralt*4:], []byte{0, 0, 0xE6, 0})
	copy(f.keys[3][(ralt+6)*4:], []byte{0x0A, 1, 0, 0}) // Fn
	return f
}

func TestRemapWritesOneKey(t *testing.T) {
	for _, dongle := range []bool{false, true} {
		f := stockKeys(dongle)
		want := f.keys
		copy(want[3][ralt*4:], []byte{0, 0xE7, 0, 0})
		if err := cmdRemap(f.board(), remapArgs{layer: 3, key: ralt, target: 0xE7}); err != nil {
			t.Fatalf("dongle=%v: %v", dongle, err)
		}
		if f.keys != want {
			t.Errorf("dongle=%v: the key table differs from the plan", dongle)
		}
		if f.writes != 1 {
			t.Errorf("dongle=%v: %d writes, want 1", dongle, f.writes)
		}
	}
}

func TestRemapResendsDroppedWriteOverDongle(t *testing.T) {
	f := stockKeys(true)
	f.drop = 1
	if err := cmdRemap(f.board(), remapArgs{layer: 3, key: ralt, target: 0xE7}); err != nil {
		t.Fatal(err)
	}
	if f.writes != 2 {
		t.Errorf("%d writes, want 2", f.writes)
	}
}

func TestRemapReportsIgnoredWriteOverCable(t *testing.T) {
	f := stockKeys(false)
	f.drop = 1
	if err := cmdRemap(f.board(), remapArgs{layer: 3, key: ralt, target: 0xE7}); err == nil {
		t.Fatal("no error, want one that says the board still sends ralt")
	}
	if f.writes != 1 {
		t.Errorf("%d writes, want 1", f.writes)
	}
}

func TestRemapSkipsWriteWhenSet(t *testing.T) {
	f := stockKeys(false)
	// Stock RAlt already sends Right Alt, though in byte 2 rather than byte 1.
	if err := cmdRemap(f.board(), remapArgs{layer: 3, key: ralt, target: 0xE6}); err != nil {
		t.Fatal(err)
	}
	if err := cmdRemap(f.board(), remapArgs{layer: 3, key: ralt}); err != nil {
		t.Fatal(err)
	}
	if f.writes != 0 {
		t.Errorf("%d writes, want none", f.writes)
	}
}

func TestParseRemap(t *testing.T) {
	got, err := parseRemap([]string{"4", "ralt", "rcmd"})
	if want := (remapArgs{layer: 3, key: ralt, target: 0xE7}); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	got, err = parseRemap([]string{"1", "0x11"})
	if want := (remapArgs{layer: 0, key: 0x11}); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	got, err = parseRemap([]string{"4"})
	if want := (remapArgs{layer: 3, whole: true}); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	for _, args := range [][]string{
		{"0", "ralt"}, {"5", "ralt"}, {"next", "ralt"},
		{"4", "cmd"}, {"4", "0x80"},
		{"4", "ralt", "cmd"}, {"4", "ralt", "0x00"},
	} {
		if _, err := parseRemap(args); err == nil {
			t.Errorf("parseRemap(%q) succeeded, want an error", args)
		}
	}
}

func TestLayerLines(t *testing.T) {
	table := make([]byte, 6*proto.ReportLen)
	set := func(code int, a proto.Action) { copy(table[code*4:], a[:]) }
	set(0x01, proto.Action{0, 0, 0x29, 0}) // esc, stock
	set(0x11, proto.Action{0, 0xE2, 0, 0}) // lwin, swapped to Alt
	set(ralt, proto.Action{0, 0xE7, 0, 0}) // ralt → rcmd
	set(0x0A, proto.Action{0, 0, 0x64, 0}) // the unnamed ISO slot next to left Shift
	lines := layerLines(table)
	if len(lines) != len(pad.Keys)+1 {
		t.Fatalf("%d lines, want one per named key plus the ISO slot: %q", len(lines), lines)
	}
	for _, want := range []string{
		"  esc        → esc",
		"  lwin       → lalt",
		"  ralt       → rcmd",
		"  q          → nothing",
		"  0x0A       → nonus_backslash",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("no line %q in %q", want, lines)
		}
	}
	if lines[0] != "  esc        → esc" || lines[len(lines)-1] != "  0x0A       → nonus_backslash" {
		t.Errorf("want esc first and the unnamed slot last: %q", lines)
	}
}

func TestRemapReadsWholeLayer(t *testing.T) {
	f := stockKeys(true)
	// Over the dongle an all-zero page reads as no reply, and a real layer has keys on every page.
	for _, k := range pad.Keys {
		f.keys[3][int(k.Code)*4+2] = 0x04
	}
	if err := cmdRemap(f.board(), remapArgs{layer: 3, whole: true}); err != nil {
		t.Fatal(err)
	}
	if f.writes != 0 {
		t.Errorf("%d writes, want none", f.writes)
	}
}

func TestDescribeKey(t *testing.T) {
	for a, want := range map[proto.Action]string{
		{0, 0, 0xE6, 0}:    "ralt",
		{0, 0xE7, 0, 0}:    "rcmd",
		{0, 0x87, 0, 0}:    "0x87",
		{}:                 "nothing",
		{0x0A, 1, 0, 0}:    "an action remap doesn't set (0A 01 00 00)",
		{0, 0xE1, 0x04, 0}: "an action remap doesn't set (00 E1 04 00)",
	} {
		if got := describeKey(a); got != want {
			t.Errorf("describeKey(% X) = %q, want %q", a, got, want)
		}
	}
}
