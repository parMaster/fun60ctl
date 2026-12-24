package main

import (
	"errors"
	"testing"

	"github.com/parMaster/fun60ctl/internal/proto"
)

var errGeneral = errors.New("general error")

// flakyFn is a fakeFn whose next sends and reads fail, as macOS does at times.
type flakyFn struct {
	*fakeFn
	failSend, failGet int
}

func (f *flakyFn) SendFeatureReport(p []byte) (int, error) {
	if f.failSend > 0 {
		f.failSend--
		return -1, errGeneral
	}
	return f.fakeFn.SendFeatureReport(p)
}

func (f *flakyFn) GetFeatureReport(p []byte) (int, error) {
	if f.failGet > 0 {
		f.failGet--
		return -1, errGeneral
	}
	return f.fakeFn.GetFeatureReport(p)
}

func TestRetriesRejectedHIDCalls(t *testing.T) {
	fn := stockFn()
	b := wiredBoard(fn)
	b.dev = &flakyFn{fakeFn: fn, failSend: 2, failGet: 2}
	got, err := b.readFnKey(1, 0x43)
	if want := (proto.Action{0, 0, 0x44, 0}); err != nil || got != want {
		t.Errorf("got % X, %v; want % X", got, err, want)
	}
}

func TestGivesUpOnDeadDevice(t *testing.T) {
	fn := stockFn()
	b := wiredBoard(fn)
	f := &flakyFn{fakeFn: fn, failSend: 100}
	b.dev = f
	if err := b.send(proto.GetInfo()); !errors.Is(err, errGeneral) {
		t.Errorf("err = %v, want the device's own error", err)
	}
	if tries := 100 - f.failSend; tries != hidAttempts {
		t.Errorf("%d tries, want %d", tries, hidAttempts)
	}
}
