package main

import (
	"fmt"
	"os"
	"time"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
	"github.com/parMaster/fun60ctl/internal/vigem"
)

func loadConfig(path string) (pad.Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return pad.Config{}, err
	}
	defer func() { _ = f.Close() }()
	cfg, err := pad.ParseConfig(f)
	if err != nil {
		return pad.Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

// cmdGamepad feeds key depth into a virtual Xbox 360 pad until Ctrl+C.
// The pad is plugged in first, so a missing driver fails before the keyboard
// is touched. On exit, streaming stops first, then the pad is unplugged.
func cmdGamepad(b board, cfg pad.Config) error {
	if b.isDongle() {
		return errNeedCable
	}
	p, err := vigem.Open()
	if err != nil {
		return err
	}
	defer func() {
		if err := p.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "fun60ctl: unplug the virtual pad:", err)
		}
	}()

	m := pad.NewMapper(cfg)
	var sent pad.Output
	first := true
	fmt.Println("virtual Xbox 360 pad is on; press Ctrl+C to stop")
	return streamDepth(b, m.Set, func(dt time.Duration) error {
		out := m.Update(dt)
		if out == sent && !first {
			return nil
		}
		sent, first = out, false
		debugf("pad %+v", out)
		return p.Update(vigem.Report{
			LeftTrigger: out.LeftTrigger, RightTrigger: out.RightTrigger,
			LX: out.LX, LY: out.LY, RX: out.RX, RY: out.RY,
		})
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
