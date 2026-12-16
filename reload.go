package main

import (
	"fmt"
	"os"
	"time"

	"github.com/parMaster/fun60ctl/internal/pad"
)

// reloadEvery is how often gamepad checks its config file for changes.
const reloadEvery = 500 * time.Millisecond

// configWatcher notices when the config file changes and parses it again.
type configWatcher struct {
	path   string
	stamp  fileStamp
	waited time.Duration
	load   func(string) ([]pad.Config, error)
}

// fileStamp tells one version of a file from the next.
type fileStamp struct {
	mod  time.Time
	size int64
}

func stampOf(path string) fileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{mod: st.ModTime(), size: st.Size()}
}

func newConfigWatcher(path string) *configWatcher {
	return &configWatcher{path: path, stamp: stampOf(path), load: loadConfig}
}

// poll returns the new configs once the file changes. A file that fails to
// parse returns the error once; poll tries again on the next change, so a
// half-saved file is read again when the editor finishes writing it.
func (w *configWatcher) poll(dt time.Duration) ([]pad.Config, error) {
	if w.waited += dt; w.waited < reloadEvery {
		return nil, nil
	}
	w.waited = 0
	stamp := stampOf(w.path)
	if stamp == w.stamp || stamp == (fileStamp{}) {
		return nil, nil // unchanged, or gone for a moment while an editor replaces it
	}
	w.stamp = stamp
	return w.load(w.path)
}

// fitsRunningPads reports why new configs can't replace the running ones
// without plugging pads in or out, or nil if they can. Plugging out a pad
// makes some games drop or crash, so that waits for a restart.
func fitsRunningPads(running, next []pad.Config) error {
	if len(next) != len(running) {
		return fmt.Errorf("the config has %d pads now and %d are running", len(next), len(running))
	}
	for i := range next {
		if next[i].Type != running[i].Type {
			return fmt.Errorf("pad %d changed from %s to %s", i+1, padNames[running[i].Type], padNames[next[i].Type])
		}
	}
	return nil
}
