// Package vigem plugs virtual pads into the ViGEmBus driver on Windows and
// feeds them reports: Xbox 360 pads and DualShock 4 pads. It talks to the
// driver directly, with the IOCTLs and structs of nefarius/ViGEmClient's
// BusShared.h and Common.h, so no ViGEmClient.dll is needed. On other
// systems, Open returns ErrUnsupported.
package vigem

import (
	"encoding/binary"
	"errors"
	"math"
)

// Report is one pad state, in Xbox 360 terms (XUSB_REPORT): buttons as
// XUSB_BUTTON bits, triggers 0..255, sticks -32767..32767 with up positive.
// A DualShock 4 pad gets the same state, translated to its own report.
type Report struct {
	Buttons                   uint16
	LeftTrigger, RightTrigger uint8
	LX, LY, RX, RY            int16
}

var (
	// ErrNoBus means the ViGEmBus driver isn't installed or isn't running.
	ErrNoBus = errors.New("ViGEmBus driver not found; install it from https://github.com/nefarius/ViGEmBus/releases")
	// ErrUnsupported means the system has no ViGEmBus.
	ErrUnsupported = errors.New("gamepad needs Windows and the ViGEmBus driver")
)

// commonVersion is VIGEM_COMMON_VERSION, checked by the driver before anything else.
const commonVersion = 1

// Kind is the kind of pad to plug in.
type Kind int

const (
	// Xbox360 is a wired Xbox 360 pad. Games name it "Controller (XBOX 360 For Windows)".
	Xbox360 Kind = iota
	// DualShock4 is a wired PlayStation 4 pad. Games name it "Wireless Controller".
	DualShock4
)

// target is how a kind plugs in: VIGEM_TARGET_TYPE and the IDs the official
// client uses.
type target struct {
	typ      uint32
	vid, pid uint16
}

var targets = map[Kind]target{
	Xbox360:    {typ: 0, vid: 0x045E, pid: 0x028E},
	DualShock4: {typ: 2, vid: 0x054C, pid: 0x05C4},
}

// IOCTL codes: CTL_CODE(FILE_DEVICE_BUS_EXTENDER, 0x801 + n, METHOD_BUFFERED, FILE_WRITE_DATA).
const (
	fileDeviceBusExtender = 0x2A
	fileWriteData         = 2
	ioctlBase             = 0x801
)

func ctlCode(function uint32) uint32 {
	return fileDeviceBusExtender<<16 | fileWriteData<<14 | function<<2
}

var (
	ioctlPluginTarget    = ctlCode(ioctlBase + 0x000)
	ioctlUnplugTarget    = ctlCode(ioctlBase + 0x001)
	ioctlCheckVersion    = ctlCode(ioctlBase + 0x002)
	ioctlWaitDeviceReady = ctlCode(ioctlBase + 0x003)
	ioctlXUSBSubmit      = ctlCode(ioctlBase + 0x201)
	ioctlDS4Submit       = ctlCode(ioctlBase + 0x202)
)

// The request structs, little-endian as the driver reads them. Each starts
// with its own size, which the driver checks.

// sizeSerial encodes the 8-byte {Size, SerialNo-or-Version} structs:
// VIGEM_UNPLUG_TARGET, VIGEM_CHECK_VERSION and VIGEM_WAIT_DEVICE_READY.
func sizeSerial(v uint32) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, 8)
	binary.LittleEndian.PutUint32(b[4:], v)
	return b
}

// pluginTarget encodes VIGEM_PLUGIN_TARGET (16 bytes).
func pluginTarget(serial uint32, k Kind) []byte {
	t := targets[k]
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b, 16)
	binary.LittleEndian.PutUint32(b[4:], serial)
	binary.LittleEndian.PutUint32(b[8:], t.typ)
	binary.LittleEndian.PutUint16(b[12:], t.vid)
	binary.LittleEndian.PutUint16(b[14:], t.pid)
	return b
}

// submit encodes the report request for a kind of pad.
func submit(k Kind, serial uint32, r Report) (ioctl uint32, in []byte) {
	if k == DualShock4 {
		return ioctlDS4Submit, ds4Submit(serial, r)
	}
	return ioctlXUSBSubmit, xusbSubmit(serial, r)
}

// xusbSubmit encodes XUSB_SUBMIT_REPORT (20 bytes).
func xusbSubmit(serial uint32, r Report) []byte {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint32(b, 20)
	binary.LittleEndian.PutUint32(b[4:], serial)
	binary.LittleEndian.PutUint16(b[8:], r.Buttons)
	b[10] = r.LeftTrigger
	b[11] = r.RightTrigger
	for i, v := range []int16{r.LX, r.LY, r.RX, r.RY} {
		binary.LittleEndian.PutUint16(b[12+2*i:], uint16(v))
	}
	return b
}

// XUSB_BUTTON bits, as Report.Buttons holds them.
const (
	xusbDpadUp     = 0x0001
	xusbDpadDown   = 0x0002
	xusbDpadLeft   = 0x0004
	xusbDpadRight  = 0x0008
	xusbStart      = 0x0010
	xusbBack       = 0x0020
	xusbLeftThumb  = 0x0040
	xusbRightThumb = 0x0080
	xusbLeftBump   = 0x0100
	xusbRightBump  = 0x0200
	xusbGuide      = 0x0400
	xusbA          = 0x1000
	xusbB          = 0x2000
	xusbX          = 0x4000
	xusbY          = 0x8000
)

// Xbox buttons and their DS4_BUTTONS bits, by position on the pad.
var ds4Buttons = []struct{ xusb, ds4 uint16 }{
	{xusbA, 1 << 5},          // cross
	{xusbB, 1 << 6},          // circle
	{xusbX, 1 << 4},          // square
	{xusbY, 1 << 7},          // triangle
	{xusbLeftBump, 1 << 8},   // L1
	{xusbRightBump, 1 << 9},  // R1
	{xusbBack, 1 << 12},      // share
	{xusbStart, 1 << 13},     // options
	{xusbLeftThumb, 1 << 14}, // L3
	{xusbRightThumb, 1 << 15},
}

const (
	ds4TriggerLeft  = 1 << 10 // L2 pressed at all
	ds4TriggerRight = 1 << 11 // R2 pressed at all
	ds4SpecialPS    = 1 << 0
	ds4DpadNone     = 0x8
)

// ds4Submit encodes DS4_SUBMIT_REPORT (20 bytes): Size, SerialNo, then
// DS4_REPORT with default packing, 9 bytes of fields padded to 10, and the
// whole struct padded to a multiple of 4.
func ds4Submit(serial uint32, r Report) []byte {
	b := make([]byte, 20)
	binary.LittleEndian.PutUint32(b, 20)
	binary.LittleEndian.PutUint32(b[4:], serial)
	b[8] = ds4Axis(int(r.LX))
	b[9] = ds4Axis(-int(r.LY)) // DS4 sticks grow downward
	b[10] = ds4Axis(int(r.RX))
	b[11] = ds4Axis(-int(r.RY))
	buttons := ds4Dpad(r.Buttons)
	for _, m := range ds4Buttons {
		if r.Buttons&m.xusb != 0 {
			buttons |= m.ds4
		}
	}
	if r.LeftTrigger > 0 {
		buttons |= ds4TriggerLeft
	}
	if r.RightTrigger > 0 {
		buttons |= ds4TriggerRight
	}
	binary.LittleEndian.PutUint16(b[12:], buttons)
	if r.Buttons&xusbGuide != 0 {
		b[14] = ds4SpecialPS
	}
	b[15] = r.LeftTrigger
	b[16] = r.RightTrigger
	return b
}

// ds4Axis maps -32767..32767 to 0..255 with 0x80 at the center.
func ds4Axis(v int) byte {
	f := min(max(float64(v)/math.MaxInt16, -1), 1)
	if f < 0 {
		return byte(math.Round(0x80 + f*0x80))
	}
	return byte(math.Round(0x80 + f*0x7F))
}

// ds4Dpad turns the four D-pad bits into the DS4 hat: 0 is north, counting
// clockwise to 7, and 8 is none. Opposite directions cancel out.
func ds4Dpad(buttons uint16) uint16 {
	x, y := 0, 0
	if buttons&xusbDpadUp != 0 {
		y++
	}
	if buttons&xusbDpadDown != 0 {
		y--
	}
	if buttons&xusbDpadRight != 0 {
		x++
	}
	if buttons&xusbDpadLeft != 0 {
		x--
	}
	hat := map[[2]int]uint16{
		{0, 1}: 0, {1, 1}: 1, {1, 0}: 2, {1, -1}: 3,
		{0, -1}: 4, {-1, -1}: 5, {-1, 0}: 6, {-1, 1}: 7,
	}
	if h, ok := hat[[2]int{x, y}]; ok {
		return h
	}
	return ds4DpadNone
}

// busPath picks the bus from the device interfaces Windows lists for ViGEmBus.
func busPath(paths []string) (string, error) {
	for _, p := range paths {
		if p != "" {
			return p, nil
		}
	}
	return "", ErrNoBus
}
