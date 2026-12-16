// Package vigem plugs a virtual Xbox 360 pad into the ViGEmBus driver on
// Windows and feeds it reports. It talks to the driver directly, with the
// IOCTLs and structs of nefarius/ViGEmClient's BusShared.h, so no
// ViGEmClient.dll is needed. On other systems, Open returns ErrUnsupported.
package vigem

import (
	"encoding/binary"
	"errors"
)

// Report is one Xbox 360 pad state (XUSB_REPORT).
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

// Xbox 360 wired pad, as the official client plugs it in.
const (
	targetXbox360 = 0
	xboxVID       = 0x045E
	xboxPID       = 0x028E
)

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
func pluginTarget(serial uint32) []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b, 16)
	binary.LittleEndian.PutUint32(b[4:], serial)
	binary.LittleEndian.PutUint32(b[8:], targetXbox360)
	binary.LittleEndian.PutUint16(b[12:], xboxVID)
	binary.LittleEndian.PutUint16(b[14:], xboxPID)
	return b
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

// busPath picks the bus from the device interfaces Windows lists for ViGEmBus.
func busPath(paths []string) (string, error) {
	for _, p := range paths {
		if p != "" {
			return p, nil
		}
	}
	return "", ErrNoBus
}
