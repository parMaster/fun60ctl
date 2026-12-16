package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/parMaster/fun60ctl/internal/pad"
)

func TestConfigWatcher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.conf")
	write := func(s string, age time.Duration) {
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		// Give each version its own time, as a real save a moment later would.
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("left_x = a d\n", time.Hour)
	w := newConfigWatcher(path)

	if cfgs, err := w.poll(reloadEvery); cfgs != nil || err != nil {
		t.Fatalf("unchanged: %v, %v", cfgs, err)
	}

	write("left_x = a\n", 30*time.Minute) // a half-saved line
	if _, err := w.poll(reloadEvery / 2); err != nil {
		t.Fatalf("before reloadEvery: %v, want no check yet", err)
	}
	if _, err := w.poll(reloadEvery / 2); err == nil || !strings.Contains(err.Error(), "line 1: left_x") {
		t.Fatalf("bad file: error %v", err)
	}
	if cfgs, err := w.poll(reloadEvery); cfgs != nil || err != nil {
		t.Fatalf("bad file again: %v, %v, want it reported once", cfgs, err)
	}

	write("left_x = a d\nright_x = q e\n", 0)
	cfgs, err := w.poll(reloadEvery)
	if err != nil || len(cfgs) != 1 || cfgs[0].Sticks[2] == nil {
		t.Fatalf("fixed file: %+v, %v", cfgs, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if cfgs, err := w.poll(reloadEvery); cfgs != nil || err != nil {
		t.Fatalf("file gone: %v, %v, want a quiet wait", cfgs, err)
	}
}

func TestFitsRunningPads(t *testing.T) {
	xbox := pad.Config{Type: pad.Xbox360}
	ds4 := pad.Config{Type: pad.DualShock4}
	cases := []struct {
		running, next []pad.Config
		want          string
	}{
		{[]pad.Config{xbox, ds4}, []pad.Config{xbox, ds4}, ""},
		{[]pad.Config{xbox}, []pad.Config{xbox, ds4}, "the config has 2 pads now and 1 are running"},
		{[]pad.Config{xbox, ds4}, []pad.Config{xbox, xbox}, "pad 2 changed from DualShock 4 to Xbox 360"},
	}
	for _, c := range cases {
		got := ""
		if err := fitsRunningPads(c.running, c.next); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("error %q, want %q", got, c.want)
		}
	}
}
