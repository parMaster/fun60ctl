package main

import (
	"fmt"
	"os"
	"time"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
	"github.com/parMaster/fun60ctl/internal/vigem"
)

func loadConfig(path string) ([]pad.Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	cfgs, err := pad.ParseConfig(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfgs, nil
}

// virtualPad is one plugged-in pad, its mapper and the last state sent to it.
type virtualPad struct {
	dev  *vigem.Pad
	m    *pad.Mapper
	sent *pad.Output // nil until the first report
}

// padKinds maps a config's pad type to the pad ViGEm plugs in, and padNames
// names it for the user.
var (
	padKinds = map[pad.Type]vigem.Kind{pad.Xbox360: vigem.Xbox360, pad.DualShock4: vigem.DualShock4}
	padNames = map[pad.Type]string{pad.Xbox360: "Xbox 360", pad.DualShock4: "DualShock 4"}
)

// cmdGamepad feeds key depth into virtual pads, one per config, until
// Ctrl+C. The pads are plugged in first, in order, so a missing driver fails
// before the keyboard is touched. On exit, streaming stops first, then the
// pads are unplugged. When the config file changes, the new mapping takes
// over while the pads stay plugged in.
func cmdGamepad(b board, path string, cfgs []pad.Config) error {
	if b.isDongle() {
		return errNeedCable
	}
	pads := make([]*virtualPad, 0, len(cfgs))
	defer func() {
		for i, p := range pads {
			if err := p.dev.Close(); err != nil {
				fmt.Fprintf(os.Stderr, "fun60ctl: unplug virtual pad %d: %v\n", i+1, err)
			}
		}
	}()
	for i, cfg := range cfgs {
		dev, err := vigem.Open(padKinds[cfg.Type])
		if err != nil {
			if i > 0 {
				return fmt.Errorf("pad %d: %w", i+1, err)
			}
			return err
		}
		pads = append(pads, &virtualPad{dev: dev, m: pad.NewMapper(cfg)})
	}

	if len(pads) == 1 {
		fmt.Printf("virtual %s pad is on; press Ctrl+C to stop\n", padNames[cfgs[0].Type])
	} else {
		for i, cfg := range cfgs {
			fmt.Printf("pad %d: virtual %s pad is on\n", i+1, padNames[cfg.Type])
		}
		fmt.Println("press Ctrl+C to stop")
	}
	fmt.Printf("watching %s: saved changes apply right away\n", path)
	set := func(d proto.Depth) {
		for _, p := range pads {
			p.m.Set(d)
		}
	}
	watch := newConfigWatcher(path)
	return streamDepth(b, set, func(dt time.Duration) error {
		if next, err := watch.poll(dt); err != nil {
			fmt.Printf("%s %v\n  still running the last good config\n", time.Now().Format("15:04:05"), err)
		} else if next != nil {
			if err := fitsRunningPads(cfgs, next); err != nil {
				fmt.Printf("%s %s: %v\n  restart fun60ctl to apply it; still running the last config\n", time.Now().Format("15:04:05"), path, err)
			} else {
				for i, p := range pads {
					p.m.Reconfigure(next[i])
				}
				cfgs = next
				fmt.Printf("%s %s reloaded\n", time.Now().Format("15:04:05"), path)
			}
		}
		for i, p := range pads {
			out := p.m.Update(dt)
			if p.sent != nil && out == *p.sent {
				continue
			}
			p.sent = &out
			debugf("pad %d %+v", i+1, out)
			err := p.dev.Update(vigem.Report{
				Buttons:     out.Buttons,
				LeftTrigger: out.LeftTrigger, RightTrigger: out.RightTrigger,
				LX: out.LX, LY: out.LY, RX: out.RX, RY: out.RY,
			})
			if err != nil {
				return fmt.Errorf("pad %d: %w", i+1, err)
			}
		}
		return nil
	})
}

// keyPresses turns depth reports into one line per key press: the code, the
// name and the deepest point, printed when the key comes back up.
type keyPresses struct {
	peak  map[byte]uint16
	print func(string)
}

func (k *keyPresses) depth(d proto.Depth) {
	if d.Travel > 0 {
		k.peak[d.Key] = max(k.peak[d.Key], d.Travel)
		return
	}
	if p, down := k.peak[d.Key]; down {
		k.print(fmt.Sprintf("0x%02X  %-10s %.2f mm", d.Key, pad.KeyName(d.Key), float64(p)/100))
		delete(k.peak, d.Key)
	}
}

// cmdKeys prints each key's code as it's released, for writing a gamepad config.
func cmdKeys(b board) error {
	k := &keyPresses{peak: map[byte]uint16{}, print: func(s string) { fmt.Println(s) }}
	fmt.Println("press keys to see their codes; Ctrl+C to stop")
	return streamDepth(b, k.depth, func(time.Duration) error { return nil })
}
