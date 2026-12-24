// Command fun60ctl reads and switches the actuation layer on a MonsGeek
// FUN60 Pro running stock firmware, over the vendor HID interface.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	hid "github.com/sstallion/go-hid"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
)

const (
	vid          = 0x3151
	pidWired     = 0x5030
	vendorPage   = 0xFFFF
	vendorUsage  = 2
	replyDelay   = 50 * time.Millisecond
	fetchDelay   = 20 * time.Millisecond // FC starts a radio fetch; its result lands this much later
	replyTimeout = time.Second
	usageMessage = `usage: fun60ctl [flags] <command>

commands:
  info               show the connected board (VID:PID, dev_id, firmware)
  actuation          show the active actuation layer (1-4)
  actuation <1-4>    switch to that actuation layer
  actuation next     switch to the next layer, wrapping 4 -> 1
  light              show the active lighting (custom 1-5, or a built-in mode)
  light <1-5>        select that custom lighting layer
  light next         select the next custom lighting layer, wrapping 5 -> 1
  fnkeys             put Fn+F/G/H/J (layers 1-4) and Fn+K (custom lighting) on the board
  fnmedia            put the Mac media keys on Fn + top row, on Fn layer 2
  fnmedia off        put F1-F12 back there
  keys               print each key's code and depth as you press it
  remap <1-4>        show what every key sends on that actuation layer
  remap <1-4> <key>  show what a key sends on that actuation layer
  remap <1-4> <key> <target>
                     make the key send target on that layer (key names come from keys)
  remap list         list the targets by name
  gamepad <config>   turn key depth into virtual Xbox 360 or DS4 pads (Windows, cable only)

flags:
`
)

// Dongle PIDs. 0x5026 is the "MonsGeek 2.4G Wireless Keyboard" receiver seen
// on a FUN60 Pro; 0x5038 is the dongle PID listed in ry5088-flasher's hardware notes.
var dongleIDs = []uint16{0x5026, 0x5038}

// FUN60 Pro dev_ids, from the vendor board catalog.
var fun60ProIDs = []uint16{2304, 2305, 2464, 2600, 2785}

var (
	flagDongle  = flag.Bool("dongle", false, "use the 2.4 GHz dongle even when a cable is connected")
	flagForce   = flag.Bool("force", false, "switch layers or lighting even if the dev_id is not a known FUN60 Pro")
	flagVerbose = flag.Bool("v", false, "print HID interfaces, raw reports and timings")
	flagVersion = flag.Bool("version", false, "print the version and exit")
)

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "fun60ctl %s\n\n", buildVersion())
		fmt.Fprint(os.Stderr, usageMessage)
		flag.PrintDefaults()
	}
	flag.Parse()
	if *flagVersion {
		fmt.Println("fun60ctl", buildVersion())
		return
	}
	if err := run(flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "fun60ctl:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	counts := map[string]byte{"actuation": proto.LayerCount, "light": proto.CustomLightCount}
	cmd := args0(args)
	count, layered := counts[cmd]
	validCmd := (len(args) == 1 && (cmd == "info" || cmd == "keys" || cmd == "fnkeys" || cmd == "fnmedia" || layered)) ||
		(len(args) == 2 && cmd == "fnmedia" && args[1] == "off") ||
		(len(args) == 2 && (layered || cmd == "gamepad")) ||
		(cmd == "remap" && len(args) >= 2 && len(args) <= 4)
	if !validCmd {
		flag.Usage()
		os.Exit(2)
	}
	var remap remapArgs
	if cmd == "remap" {
		if args[1] == "list" {
			cmdRemapList()
			return nil
		}
		r, err := parseRemap(args[1:])
		if err != nil {
			return err
		}
		remap = r
	}
	// Long-running commands say which build is running. The others print only
	// their answer, so scripts can read it.
	if cmd == "gamepad" || cmd == "keys" {
		fmt.Println("fun60ctl", buildVersion())
	}
	if len(args) == 2 && layered {
		if _, err := targetLayer(args[1], 0, count); err != nil {
			return err
		}
	}
	var cfg []pad.Config
	if cmd == "gamepad" {
		c, err := loadConfig(args[1])
		if err != nil {
			return err
		}
		cfg = c
	}
	start := time.Now()
	if err := hid.Init(); err != nil {
		return fmt.Errorf("init hidapi: %w", err)
	}
	defer func() { _ = hid.Exit() }()
	openShared()

	b, err := openBoard()
	if err != nil {
		return err
	}
	defer func() { _ = b.dev.Close() }()
	defer func() { debugf("total %v", time.Since(start).Round(time.Millisecond)) }()

	switch {
	case cmd == "info":
		return cmdInfo(b)
	case cmd == "keys":
		return cmdKeys(b)
	case cmd == "fnkeys":
		return cmdFnKeys(b)
	case cmd == "fnmedia":
		return cmdFnMedia(b, len(args) == 1)
	case cmd == "remap":
		return cmdRemap(b, remap)
	case cmd == "gamepad":
		return cmdGamepad(b, args[1], cfg)
	case args[0] == "light" && len(args) == 1:
		return cmdGetLight(b)
	case args[0] == "light":
		return cmdSetLight(b, args[1])
	case len(args) == 1:
		return cmdGetLayer(b)
	default:
		return cmdSetLayer(b, args[1])
	}
}

func args0(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

// device is the part of *hid.Device that board uses, so tests can fake it.
type device interface {
	SendFeatureReport(p []byte) (int, error)
	GetFeatureReport(p []byte) (int, error)
	Close() error
}

type board struct {
	dev  device
	info hid.DeviceInfo
}

func (b board) link() string {
	if b.isDongle() {
		return "dongle"
	}
	return "wired"
}

// openBoard finds the vendor config interface. Wired wins unless -dongle is set.
func openBoard() (board, error) {
	var found []hid.DeviceInfo
	err := hid.Enumerate(vid, hid.ProductIDAny, func(info *hid.DeviceInfo) error {
		debugf("found %04x:%04x page=0x%04X usage=%d if=%d %q",
			info.VendorID, info.ProductID, info.UsagePage, info.Usage, info.InterfaceNbr, info.Path)
		if (info.ProductID == pidWired || slices.Contains(dongleIDs, info.ProductID)) &&
			info.UsagePage == vendorPage && info.Usage == vendorUsage {
			found = append(found, *info)
		}
		return nil
	})
	if err != nil {
		return board{}, fmt.Errorf("enumerate HID: %w", err)
	}

	want := append([]uint16{pidWired}, dongleIDs...)
	if *flagDongle {
		want = dongleIDs
	}
	for _, pid := range want {
		for _, info := range found {
			if info.ProductID != pid {
				continue
			}
			dev, err := hid.OpenPath(info.Path)
			if err != nil {
				debugf("open %s: %v", info.Path, err)
				continue
			}
			debugf("using %04x:%04x (%s)", info.VendorID, info.ProductID, info.Path)
			return board{dev: dev, info: info}, nil
		}
	}
	if *flagDongle {
		return board{}, errors.New("no dongle vendor interface found (3151:5026 or 3151:5038, page 0xFFFF)")
	}
	return board{}, errors.New("no keyboard found (3151:5030 wired, 3151:5026 or 3151:5038 dongle); run with -v to list interfaces")
}

func (b board) isDongle() bool { return slices.Contains(dongleIDs, b.info.ProductID) }

// errNoAnswer means the dongle never relayed a reply. The usual cause is a
// dongle with no keyboard behind it: the board is off, asleep, or in another mode.
var errNoAnswer = errors.New("the keyboard didn't answer through the 2.4 GHz dongle; check that it's on and in 2.4 GHz mode")

// send writes one frame without waiting for a reply.
func (b board) send(frame [proto.ReportLen]byte) error {
	out := make([]byte, 1+proto.ReportLen) // byte 0 is report ID 0
	copy(out[1:], frame[:])
	debugf("send % X", frame[:9]) // byte 8 holds the SET_LED checksum
	if _, err := retryHID(func() (int, error) { return b.dev.SendFeatureReport(out) }); err != nil {
		return fmt.Errorf("send 0x%02X: %w", frame[0], err)
	}
	return nil
}

// receive fetches the current reply into in and returns its length.
func (b board) receive(in []byte) (int, error) {
	return retryHID(func() (int, error) { return b.dev.GetFeatureReport(in) })
}

const (
	hidAttempts   = 4
	hidRetryDelay = 100 * time.Millisecond
)

// retryHID repeats a HID call that fails. macOS now and then rejects one with
// "general error", over the cable and the dongle alike, and the same call goes
// through a moment later. Every frame sets an absolute state, so sending one
// twice is safe.
func retryHID(call func() (int, error)) (int, error) {
	for i := 1; ; i++ {
		n, err := call()
		if err == nil || i == hidAttempts {
			return n, err
		}
		debugf("HID call failed, attempt %d of %d: %v", i, hidAttempts, err)
		time.Sleep(hidRetryDelay)
	}
}

// transact sends one frame and polls until a reply echoes its opcode.
// Over the dongle, GET_REPORT returns the dongle's own status frame or the
// previous reply, so each poll first sends FC to fetch the keyboard's answer.
// FC starts a fetch over the radio, and the reply lands in the dongle about
// fetchDelay later. An FC sent before the keyboard has replied fetches
// nothing and yields zeros until the next FC, hence one per poll.
func (b board) transact(frame [proto.ReportLen]byte) ([]byte, error) {
	t0 := time.Now()
	if err := b.send(frame); err != nil {
		return nil, err
	}
	var last []byte
	for time.Since(t0) < replyTimeout {
		time.Sleep(replyDelay)
		if b.isDongle() {
			if err := b.send(proto.FetchReply()); err != nil {
				return nil, err
			}
			time.Sleep(fetchDelay)
		}
		in := make([]byte, 1+proto.ReportLen)
		n, err := b.receive(in)
		if err != nil {
			return nil, fmt.Errorf("read reply to 0x%02X: %w", frame[0], err)
		}
		last = in[:n]
		debugf("recv % X (%v)", last[:min(n, 10)], time.Since(t0).Round(time.Millisecond))
		if proto.Echoes(last, frame[0]) {
			return last, nil
		}
	}
	if b.isDongle() {
		return nil, errNoAnswer
	}
	return last, nil // the parser reports the mismatch with the last bytes seen
}

func (b board) readInfo() (proto.Info, error) {
	r, err := b.transact(proto.GetInfo())
	if err != nil {
		return proto.Info{}, err
	}
	return proto.ParseInfo(r)
}

func (b board) readLayer() (byte, error) {
	r, err := b.transact(proto.GetLayer())
	if err != nil {
		return 0, err
	}
	return proto.ParseLayer(r)
}

func cmdInfo(b board) error {
	info, err := b.readInfo()
	if err != nil {
		return err
	}
	model := "unknown model"
	if slices.Contains(fun60ProIDs, info.DevID) {
		model = "FUN60 Pro"
	}
	fmt.Printf("%04x:%04x %s  dev_id %d (%s)  firmware %s\n",
		b.info.VendorID, b.info.ProductID, b.link(), info.DevID, model, info.Version)
	return nil
}

func cmdGetLayer(b board) error {
	l, err := b.readLayer()
	if err != nil {
		return err
	}
	fmt.Println(l + 1)
	return nil
}

// checkModel refuses to write to a board that isn't a known FUN60 Pro, unless -force is set.
func checkModel(b board) error {
	if *flagForce {
		return nil
	}
	info, err := b.readInfo()
	if err != nil {
		return err
	}
	if !slices.Contains(fun60ProIDs, info.DevID) {
		return fmt.Errorf("dev_id %d is not a known FUN60 Pro; use -force to try anyway", info.DevID)
	}
	return nil
}

// writeConfirmed sends a write, then reads back with done until it reports
// the write landed. Over the cable it reads back once. Over the dongle the
// keyboard never relays a reply to a write, and a frame sent right after it
// replaces it in the dongle before it goes out over the radio. So the read-back
// waits replyDelay first, then repeats until done or replyTimeout passes.
// It returns false with no error when the board still disagrees.
func writeConfirmed(b board, frame [proto.ReportLen]byte, done func() (bool, error)) (bool, error) {
	if !b.isDongle() {
		if _, err := b.transact(frame); err != nil {
			return false, err
		}
		ok, err := done()
		if err != nil {
			return false, fmt.Errorf("sent, but read-back failed: %w", err)
		}
		return ok, nil
	}
	if err := b.send(frame); err != nil {
		return false, err
	}
	time.Sleep(replyDelay)
	t0 := time.Now()
	for {
		ok, err := done()
		if err != nil {
			return false, fmt.Errorf("sent, but read-back failed: %w", err)
		}
		if ok || time.Since(t0) >= replyTimeout {
			return ok, nil
		}
	}
}

func cmdSetLayer(b board, arg string) error {
	if err := checkModel(b); err != nil {
		return err
	}
	// Only "next" depends on the current layer.
	var current byte
	if arg == "next" {
		l, err := b.readLayer()
		if err != nil {
			return err
		}
		current = l
	}
	target, err := targetLayer(arg, current, proto.LayerCount)
	if err != nil {
		return err
	}
	frame, err := proto.SetLayer(target)
	if err != nil {
		return err
	}
	var got byte
	ok, err := writeConfirmed(b, frame, func() (bool, error) {
		l, err := b.readLayer()
		got = l
		return l == target, err
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("asked for layer %d, board reports %d", target+1, got+1)
	}
	fmt.Println(got + 1)
	return nil
}

func (b board) readLED() (proto.LED, error) {
	r, err := b.transact(proto.GetLED())
	if err != nil {
		return proto.LED{}, err
	}
	return proto.ParseLED(r)
}

func describeLED(l proto.LED) string {
	if n, custom := l.Custom(); custom {
		return fmt.Sprintf("custom %d", n+1)
	}
	return fmt.Sprintf("built-in mode %d", l.Mode())
}

func cmdGetLight(b board) error {
	l, err := b.readLED()
	if err != nil {
		return err
	}
	fmt.Println(describeLED(l))
	return nil
}

// cmdSetLight selects a custom lighting layer. It changes only the mode and the
// layer nibble of the current LED params, so brightness and the rest stay as set.
func cmdSetLight(b board, arg string) error {
	if err := checkModel(b); err != nil {
		return err
	}
	cur, err := b.readLED()
	if err != nil {
		return err
	}
	target, err := lightTarget(arg, cur)
	if err != nil {
		return err
	}
	var got proto.LED
	ok, err := writeConfirmed(b, proto.SetLED(cur.WithCustom(target)), func() (bool, error) {
		l, err := b.readLED()
		got = l
		n, custom := l.Custom()
		return custom && n == target, err
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("asked for custom %d, board reports %s", target+1, describeLED(got))
	}
	fmt.Println(describeLED(got))
	return nil
}

// lightTarget picks the 0-based custom layer: "next" steps from the current
// custom layer, or starts at custom 1 when a built-in mode is showing.
func lightTarget(arg string, cur proto.LED) (byte, error) {
	n, custom := cur.Custom()
	if arg == "next" && !custom {
		return 0, nil
	}
	return targetLayer(arg, n, proto.CustomLightCount)
}

func debugf(format string, a ...any) {
	if *flagVerbose {
		fmt.Fprintf(os.Stderr, format+"\n", a...)
	}
}
