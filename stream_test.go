package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	hid "github.com/sstallion/go-hid"

	"github.com/parMaster/fun60ctl/internal/proto"
)

// fakeReader hands out scripted input reports, then times out, or fails with err.
type fakeReader struct {
	mu      sync.Mutex
	reports [][]byte
	err     error
	closed  bool
}

func (f *fakeReader) ReadWithTimeout(p []byte, _ time.Duration) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reports) > 0 {
		n := copy(p, f.reports[0])
		f.reports = f.reports[1:]
		return n, nil
	}
	if f.err != nil {
		return -1, f.err
	}
	time.Sleep(time.Millisecond)
	return 0, hid.ErrTimeout
}

func (f *fakeReader) Close() error { f.closed = true; return nil }

// fakeWired records the frames sent to a wired board.
type fakeWired struct{ sent [][]byte }

func (f *fakeWired) SendFeatureReport(p []byte) (int, error) {
	f.sent = append(f.sent, append([]byte(nil), p[1:9]...))
	return len(p), nil
}
func (f *fakeWired) GetFeatureReport([]byte) (int, error) { return 0, nil }
func (f *fakeWired) Close() error                         { return nil }

func TestStartStreamingSendsOffOnThenOff(t *testing.T) {
	f := &fakeWired{}
	stop, err := startStreaming(board{dev: f, info: hid.DeviceInfo{ProductID: pidWired}})
	if err != nil {
		t.Fatal(err)
	}
	stop()
	want := [][]byte{{0x1B, 0, 0, 0, 0, 0, 0, 0xE4}, {0x1B, 1, 0, 0, 0, 0, 0, 0xE3}, {0x1B, 0, 0, 0, 0, 0, 0, 0xE4}}
	if len(f.sent) != len(want) {
		t.Fatalf("sent %d frames, want %d", len(f.sent), len(want))
	}
	for i := range want {
		if string(f.sent[i]) != string(want[i]) {
			t.Errorf("frame %d = % X, want % X", i, f.sent[i], want[i])
		}
	}
}

func TestStartStreamingOverDongleSendsOffTwice(t *testing.T) {
	f := &fakeDongle{}
	stop, err := startStreaming(dongleBoard(f))
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if want := []byte{proto.OpDepth, proto.OpDepth, proto.OpDepth, proto.OpDepth}; string(f.sent) != string(want) {
		t.Fatalf("sent % X, want off, on, off, off", f.sent)
	}
}

func TestDepthCandidateMatchesTheBoardsLink(t *testing.T) {
	depth := func(pid uint16) *hid.DeviceInfo {
		return &hid.DeviceInfo{ProductID: pid, UsagePage: vendorPage, Usage: 1}
	}
	cmd := &hid.DeviceInfo{ProductID: dongleIDs[0], UsagePage: vendorPage, Usage: vendorUsage}
	if !isDepthCandidate(depth(dongleIDs[0]), dongleIDs[0]) {
		t.Error("the dongle's depth collection isn't a candidate over the dongle")
	}
	if isDepthCandidate(depth(pidWired), dongleIDs[0]) {
		t.Error("the cable's depth collection is a candidate over the dongle")
	}
	if isDepthCandidate(cmd, dongleIDs[0]) {
		t.Error("the command collection is a depth candidate")
	}
}

func TestGamepadRefusesDongle(t *testing.T) {
	err := cmdGamepad(dongleBoard(&fakeDongle{}), "pad.conf", nil)
	if !errors.Is(err, errNeedCable) {
		t.Fatalf("err = %v, want errNeedCable", err)
	}
}

func TestDepthStreamSkipsLayerReportsAndFailedReaders(t *testing.T) {
	good := &fakeReader{reports: [][]byte{
		{proto.DepthReportID, 0x1B, 0x6C, 0x01, 0x08}, // Q at 3.64 mm
		{proto.DepthReportID, 0x0F, 0x01},             // layer announcement
		{proto.DepthReportID, 0x1B, 0x00, 0x00, 0x08}, // Q released
	}}
	broken := &fakeReader{err: errors.New("access denied")}
	s := startDepthStream([]reader{broken, good}, []string{"consumer", "vendor"})

	var got []proto.Depth
	ctx, cancel := context.WithCancel(context.Background())
	err := pump(ctx, s, func(d proto.Depth) {
		got = append(got, d)
		if len(got) == 2 {
			cancel()
		}
	}, func(time.Duration) error { return nil })
	s.Close()
	if err != nil {
		t.Fatalf("pump: %v (one broken reader must not stop the stream)", err)
	}
	want := []proto.Depth{{Key: 0x08, Travel: 364}, {Key: 0x08, Travel: 0}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !good.closed || !broken.closed {
		t.Error("Close didn't close every reader")
	}
}

func TestDepthStreamFailsWhenAllReadersFail(t *testing.T) {
	s := startDepthStream([]reader{&fakeReader{err: errors.New("unplugged")}}, []string{"vendor"})
	defer s.Close()
	err := pump(context.Background(), s, func(proto.Depth) {}, func(time.Duration) error { return nil })
	if err == nil {
		t.Fatal("pump returned nil, want the read error")
	}
}

func TestKeyPressesPrintOnRelease(t *testing.T) {
	var lines []string
	k := &keyPresses{peak: map[byte]uint16{}, print: func(s string) { lines = append(lines, s) }}
	for _, d := range []proto.Depth{
		{Key: 0x08, Travel: 10}, {Key: 0x29, Travel: 50}, {Key: 0x08, Travel: 364},
		{Key: 0x08, Travel: 200}, {Key: 0x08, Travel: 0}, {Key: 0x29, Travel: 0}, {Key: 0x29, Travel: 0},
	} {
		k.depth(d)
	}
	want := []string{"0x08  q          3.64 mm", "0x29  space      0.50 mm"}
	if len(lines) != len(want) || lines[0] != want[0] || lines[1] != want[1] {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
}
