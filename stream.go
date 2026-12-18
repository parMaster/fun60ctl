package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	hid "github.com/sstallion/go-hid"

	"github.com/parMaster/fun60ctl/internal/proto"
)

const (
	tickInterval = 10 * time.Millisecond  // how often outputs are recomputed
	readTimeout  = 100 * time.Millisecond // how long a reader blocks before checking for stop
)

// errNeedCable: gamepad hasn't been tried over the dongle yet, though depth streams there too.
var errNeedCable = errors.New("gamepad works only over the USB cable for now; connect the cable and leave out -dongle")

// reader is the part of *hid.Device that reads input reports, so tests can fake it.
type reader interface {
	ReadWithTimeout(p []byte, timeout time.Duration) (int, error)
	Close() error
}

// depthStream reads depth reports from every matching collection. On
// Windows each top-level collection of an interface is its own HID path, and
// depth arrives on MI_01&Col05; on other systems a match may be listed twice.
type depthStream struct {
	readers []reader
	depths  chan proto.Depth
	errs    chan error
	stop    chan struct{}
	wg      sync.WaitGroup
	alive   atomic.Int32 // readers still running; the stream fails when the last one does
}

// Depth reports arrive on interface 1, in the vendor collection with usage 1,
// both on the cable and on the dongle. The command interface is the vendor
// collection with usage 2.
func isDepthCandidate(info *hid.DeviceInfo, pid uint16) bool {
	return info.ProductID == pid && info.UsagePage == vendorPage && info.Usage == 1
}

// openDepthStream listens on the depth collections of the board's own PID,
// so a cable and a dongle plugged in together don't mix their reports.
func openDepthStream(pid uint16) (*depthStream, error) {
	var readers []reader
	var paths []string
	err := hid.Enumerate(vid, pid, func(info *hid.DeviceInfo) error {
		if !isDepthCandidate(info, pid) || slices.Contains(paths, info.Path) {
			return nil
		}
		dev, err := hid.OpenPath(info.Path)
		if err != nil {
			debugf("depth: open page=0x%04X usage=%d %s: %v", info.UsagePage, info.Usage, info.Path, err)
			return nil
		}
		debugf("depth: listening on page=0x%04X usage=%d %s", info.UsagePage, info.Usage, info.Path)
		readers = append(readers, dev)
		paths = append(paths, info.Path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("enumerate HID: %w", err)
	}
	if len(readers) == 0 {
		return nil, errors.New("found no interface to read key depth from; run with -v to list interfaces")
	}
	return startDepthStream(readers, paths), nil
}

func startDepthStream(readers []reader, names []string) *depthStream {
	s := &depthStream{
		readers: readers,
		depths:  make(chan proto.Depth, 256),
		errs:    make(chan error, 1),
		stop:    make(chan struct{}),
	}
	s.alive.Store(int32(len(readers)))
	for i, r := range readers {
		s.wg.Add(1)
		go s.read(r, names[i])
	}
	return s
}

func (s *depthStream) read(r reader, name string) {
	defer s.wg.Done()
	buf := make([]byte, 1+proto.ReportLen)
	reported := false
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		n, err := r.ReadWithTimeout(buf, readTimeout)
		if errors.Is(err, hid.ErrTimeout) {
			continue
		}
		if err != nil {
			// A candidate that can't be read is fine while another one delivers.
			debugf("depth: read %s: %v", name, err)
			if s.alive.Add(-1) == 0 {
				s.errs <- fmt.Errorf("read key depth: %w", err)
			}
			return
		}
		d, ok := proto.ParseDepth(buf[:n])
		if !ok {
			debugf("depth: skip % X", buf[:min(n, 8)])
			continue
		}
		if !reported {
			debugf("depth: reports arrive on %s", name)
			reported = true
		}
		select {
		case s.depths <- d:
		case <-s.stop:
			return
		}
	}
}

// Close stops the readers, waits for them, and closes the devices.
func (s *depthStream) Close() {
	close(s.stop)
	s.wg.Wait()
	for _, r := range s.readers {
		_ = r.Close()
	}
}

// startStreaming turns depth streaming on. "Off" goes first, in case an
// earlier run crashed with streaming on. The returned func turns it off;
// call it on every exit, because the board streams until told to stop.
// The dongle gets "off" twice, because the radio can drop a frame and no
// reply tells whether it arrived.
func startStreaming(b board) (func(), error) {
	if err := b.send(proto.StreamDepth(false)); err != nil {
		return nil, err
	}
	time.Sleep(replyDelay)
	if err := b.send(proto.StreamDepth(true)); err != nil {
		return nil, err
	}
	return func() {
		err := b.send(proto.StreamDepth(false))
		if err == nil && b.isDongle() {
			time.Sleep(replyDelay)
			err = b.send(proto.StreamDepth(false))
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "fun60ctl: couldn't turn depth streaming off; run fun60ctl keys and press Ctrl+C, or replug the keyboard:", err)
		}
	}, nil
}

// streamDepth turns streaming on, feeds each depth report to onDepth, and
// calls onTick every tickInterval with the time since the last tick. It runs
// until Ctrl+C, the console window closing (SIGTERM on Windows), or an error,
// and turns streaming off on the way out.
func streamDepth(b board, onDepth func(proto.Depth), onTick func(time.Duration) error) error {
	if err := checkModel(b); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	s, err := openDepthStream(b.info.ProductID)
	if err != nil {
		return err
	}
	defer s.Close()
	stop, err := startStreaming(b)
	if err != nil {
		return err
	}
	defer stop()
	return pump(ctx, s, onDepth, onTick)
}

// pump runs the event loop. Before each tick it drains every pending depth
// report, since several can arrive in the same millisecond.
func pump(ctx context.Context, s *depthStream, onDepth func(proto.Depth), onTick func(time.Duration) error) error {
	tick := time.NewTicker(tickInterval)
	defer tick.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-s.errs:
			return err
		case d := <-s.depths:
			onDepth(d)
		case now := <-tick.C:
			for drained := false; !drained; {
				select {
				case d := <-s.depths:
					onDepth(d)
				default:
					drained = true
				}
			}
			if err := onTick(now.Sub(last)); err != nil {
				return err
			}
			last = now
		}
	}
}
