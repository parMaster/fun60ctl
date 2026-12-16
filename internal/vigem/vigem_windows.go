package vigem

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// busGUID is GUID_DEVINTERFACE_BUSENUM_VIGEM.
var busGUID = windows.GUID{
	Data1: 0x96E42B22, Data2: 0xF5E9, Data3: 0x42F8,
	Data4: [8]byte{0xB0, 0x43, 0xED, 0x0F, 0x93, 0x2F, 0x01, 0x4F},
}

// maxSerial bounds the search for a free pad slot on the bus.
const maxSerial = 64

// Pad is a virtual pad plugged into ViGEmBus.
type Pad struct {
	bus    windows.Handle
	serial uint32
	kind   Kind
}

// Open finds ViGEmBus, plugs in a pad of the given kind, and waits until it
// takes reports.
// The driver unplugs the pad by itself if the process dies without Close.
func Open(k Kind) (*Pad, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &busGUID, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return nil, fmt.Errorf("%w (%w)", ErrNoBus, err)
	}
	path, err := busPath(paths)
	if err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	bus, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("open ViGEmBus: %w", err)
	}
	p := &Pad{bus: bus, kind: k}
	if err := p.ioctl(ioctlCheckVersion, sizeSerial(commonVersion)); err != nil {
		_ = windows.CloseHandle(bus)
		return nil, fmt.Errorf("ViGEmBus rejected protocol version %d; update the driver: %w", commonVersion, err)
	}
	if err := p.plugIn(); err != nil {
		_ = windows.CloseHandle(bus)
		return nil, err
	}
	return p, nil
}

// plugIn takes the first free serial, the same way ViGEmClient does: the bus
// refuses a plugin on a serial that's already in use.
func (p *Pad) plugIn() error {
	var lastErr error
	for serial := uint32(1); serial <= maxSerial; serial++ {
		if err := p.ioctl(ioctlPluginTarget, pluginTarget(serial, p.kind)); err != nil {
			lastErr = err
			continue
		}
		p.serial = serial
		// Drivers older than v1.17 don't know this IOCTL and plug in synchronously.
		err := p.ioctl(ioctlWaitDeviceReady, sizeSerial(serial))
		if err == nil || errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		_ = p.ioctl(ioctlUnplugTarget, sizeSerial(serial))
		return fmt.Errorf("wait for the virtual pad: %w", err)
	}
	return fmt.Errorf("plug in a virtual pad (tried %d slots): %w", maxSerial, lastErr)
}

// Update sends a new pad state.
func (p *Pad) Update(r Report) error {
	if err := p.ioctl(submit(p.kind, p.serial, r)); err != nil {
		return fmt.Errorf("update the virtual pad: %w", err)
	}
	return nil
}

// Close unplugs the pad and closes the bus.
func (p *Pad) Close() error {
	err := p.ioctl(ioctlUnplugTarget, sizeSerial(p.serial))
	if cerr := windows.CloseHandle(p.bus); err == nil {
		err = cerr
	}
	return err
}

func (p *Pad) ioctl(code uint32, in []byte) error {
	var n uint32
	return windows.DeviceIoControl(p.bus, code, &in[0], uint32(len(in)), nil, 0, &n, nil)
}

// submit encodes the report request for a kind of pad.
func submit(k Kind, serial uint32, r Report) (ioctl uint32, in []byte) {
	if k == DualShock4 {
		return ioctlDS4Submit, ds4Submit(serial, r)
	}
	return ioctlXUSBSubmit, xusbSubmit(serial, r)
}
