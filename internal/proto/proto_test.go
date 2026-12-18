package proto

import (
	"errors"
	"testing"
)

func headerSum(f [ReportLen]byte) byte {
	var s byte
	for _, b := range f[:8] {
		s += b
	}
	return s
}

func TestFramesSumToFF(t *testing.T) {
	set, err := SetLayer(2)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][ReportLen]byte{
		"GetInfo":  GetInfo(),
		"GetLayer": GetLayer(),
		"SetLayer": set,
	}
	for name, f := range cases {
		if s := headerSum(f); s != 0xFF {
			t.Errorf("%s: header sums to 0x%02X, want 0xFF", name, s)
		}
		for i, b := range f[8:] {
			if b != 0 {
				t.Errorf("%s: byte %d = 0x%02X, want 0 padding", name, i+8, b)
			}
		}
	}
}

// Known-good vector: GET_INFOR (0x8F) carries checksum 0x70.
func TestGetInfoMatchesFlasherVector(t *testing.T) {
	f := GetInfo()
	if f[0] != 0x8F || f[7] != 0x70 {
		t.Fatalf("got op 0x%02X checksum 0x%02X, want 0x8F / 0x70", f[0], f[7])
	}
}

func TestFetchReplyHasNoChecksum(t *testing.T) {
	f := FetchReply()
	if f[0] != OpFetchReply {
		t.Fatalf("op = 0x%02X, want 0xFC", f[0])
	}
	for i, b := range f[1:] {
		if b != 0 {
			t.Fatalf("byte %d = 0x%02X, want 0", i+1, b)
		}
	}
}

// Captured on hardware: the write that selects custom lighting layer 1.
func TestSetLEDMatchesHardwareVector(t *testing.T) {
	f := SetLED(LED{0x0D, 0x04, 0x04, 0x00, 0x00, 0xC8, 0xC8})
	want := []byte{0x07, 0x0D, 0x04, 0x04, 0x00, 0x00, 0xC8, 0xC8, 0x53}
	if string(f[:9]) != string(want) {
		t.Fatalf("got % X, want % X", f[:9], want)
	}
	for i, b := range f[9:] {
		if b != 0 {
			t.Fatalf("byte %d = 0x%02X, want 0 padding", i+9, b)
		}
	}
}

func TestParseLED(t *testing.T) {
	cases := []struct {
		name   string
		resp   []byte
		mode   byte
		layer  byte
		custom bool
	}{
		{"custom 1", []byte{0x00, 0x87, 0x0D, 0x04, 0x04, 0x00, 0x00, 0xC8, 0xC8}, 0x0D, 0, true},
		{"custom 2", []byte{0x00, 0x87, 0x0D, 0x04, 0x04, 0x10, 0x00, 0xC8, 0xC8}, 0x0D, 1, true},
		{"always on", []byte{0x00, 0x87, 0x01, 0x02, 0x04, 0x06, 0xFA, 0xFF, 0xFA}, 0x01, 0, false},
	}
	for _, c := range cases {
		l, err := ParseLED(c.resp)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		layer, custom := l.Custom()
		if l.Mode() != c.mode || custom != c.custom || (custom && layer != c.layer) {
			t.Errorf("%s: mode 0x%02X layer %d custom %v", c.name, l.Mode(), layer, custom)
		}
	}
	if _, err := ParseLED([]byte{0x00, 0x84, 0x00}); !errors.Is(err, ErrBadReply) {
		t.Errorf("wrong echo: err = %v, want ErrBadReply", err)
	}
}

func TestWithCustomKeepsOtherBytes(t *testing.T) {
	alwaysOn := LED{0x01, 0x02, 0x04, 0x06, 0xFA, 0xFF, 0xFA}
	got := alwaysOn.WithCustom(2)
	want := LED{0x0D, 0x02, 0x04, 0x26, 0xFA, 0xFF, 0xFA}
	if got != want {
		t.Fatalf("got % X, want % X", got, want)
	}
}

func TestSetLayerFrame(t *testing.T) {
	f, err := SetLayer(3)
	if err != nil {
		t.Fatal(err)
	}
	if f[0] != OpSetProfile || f[1] != 3 || f[7] != 0xFF-0x04-0x03 {
		t.Fatalf("got % X", f[:8])
	}
	if _, err := SetLayer(4); err == nil {
		t.Fatal("SetLayer(4) should fail")
	}
}

func TestParseInfo(t *testing.T) {
	// dev_id 2304 = 0x0900 LE, version major 3 minor 6 -> v306
	body := []byte{0x8F, 0x00, 0x09, 0, 0, 0, 0, 6, 3, 0, 0}
	for name, resp := range map[string][]byte{
		"plain":          body,
		"with report id": append([]byte{0}, body...),
	} {
		got, err := ParseInfo(resp)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.DevID != 2304 || got.Version != "v306" {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestParseLayer(t *testing.T) {
	body := []byte{0x84, 2, 0, 0, 0, 0, 0, 0}
	for name, resp := range map[string][]byte{
		"plain":          body,
		"with report id": append([]byte{0}, body...),
	} {
		got, err := ParseLayer(resp)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != 2 {
			t.Errorf("%s: got %d, want 2", name, got)
		}
	}
}

func TestParseRejectsWrongEcho(t *testing.T) {
	if _, err := ParseInfo([]byte{0x84, 0, 9, 0, 0, 0, 0, 6, 3}); !errors.Is(err, ErrBadReply) {
		t.Errorf("ParseInfo: got %v, want ErrBadReply", err)
	}
	if _, err := ParseLayer([]byte{0x8F, 1}); !errors.Is(err, ErrBadReply) {
		t.Errorf("ParseLayer: got %v, want ErrBadReply", err)
	}
	if _, err := ParseLayer([]byte{0x84, 7}); !errors.Is(err, ErrBadReply) {
		t.Errorf("ParseLayer out of range: got %v, want ErrBadReply", err)
	}
	if _, err := ParseLayer(nil); !errors.Is(err, ErrBadReply) {
		t.Errorf("ParseLayer(nil): got %v, want ErrBadReply", err)
	}
}

func TestStreamDepthMatchesVendorApp(t *testing.T) {
	// Captured from the vendor app's simulation mode.
	cases := map[bool][]byte{
		true:  {0x1B, 0x01, 0, 0, 0, 0, 0, 0xE3},
		false: {0x1B, 0x00, 0, 0, 0, 0, 0, 0xE4},
	}
	for on, want := range cases {
		f := StreamDepth(on)
		if string(f[:8]) != string(want) {
			t.Errorf("on=%v: % X, want % X", on, f[:8], want)
		}
	}
}

func TestParseDepth(t *testing.T) {
	report := make([]byte, 31) // a captured depth report: Q at 3.64 mm
	copy(report, []byte{0x1B, 0x6C, 0x01, 0x08})
	cases := []struct {
		name string
		in   []byte
		want Depth
		ok   bool
	}{
		{"without report ID", report, Depth{Key: 0x08, Travel: 364}, true},
		{"with report ID", append([]byte{DepthReportID}, report...), Depth{Key: 0x08, Travel: 364}, true},
		{"layer announcement", []byte{0x0F, 0x01, 0, 0}, Depth{}, false},
		{"layer announcement with report ID", []byte{DepthReportID, 0x0F, 0x01, 0, 0}, Depth{}, false},
		{"too short", []byte{DepthReportID, 0x1B, 0x6C}, Depth{}, false},
		{"empty", nil, Depth{}, false},
	}
	for _, c := range cases {
		got, ok := ParseDepth(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %+v, %v; want %+v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestFnKeyFrames(t *testing.T) {
	// J is key 0x2D: byte 180 of the table, so page 2, offset 52.
	f, off := GetFnPage(1, 0x2D)
	if want := []byte{0x90, 0, 1, 0xFF, 2, 0, 0, 0x6D}; string(f[:8]) != string(want) || off != 52 {
		t.Errorf("get: % X offset %d, want % X offset 52", f[:8], off, want)
	}
	f = SetFnKey(1, 0x2D, SwitchLayerAction(3))
	if want := []byte{0x10, 0, 1, 0x2D, 0, 0, 0, 0xC1, 8, 0, 4, 3}; string(f[:12]) != string(want) {
		t.Errorf("set: % X, want % X", f[:12], want)
	}
}

func TestKeyFramesMatchVendorApp(t *testing.T) {
	// RAlt is key 0x41: byte 260 of the table, so page 4, offset 4.
	f, off := GetKeyPage(3, 0x41)
	if want := []byte{0x8A, 3, 0xFF, 4, 0, 0, 0, 0x6F}; string(f[:8]) != string(want) || off != 4 {
		t.Errorf("get: % X offset %d, want % X offset 4", f[:8], off, want)
	}
	// Captured from the vendor app: RAlt on layer 4 mapped to "Win" (0xE3) and to "A" (0x04).
	for u, want := range map[byte][]byte{
		0xE3: {0x0A, 3, 0x41, 0, 0, 1, 0, 0xB0, 0, 0xE3, 0, 0},
		0x04: {0x0A, 3, 0x41, 0, 0, 1, 0, 0xB0, 0, 0x04, 0, 0},
	} {
		f := SetKey(3, 0x41, u)
		if string(f[:12]) != string(want) {
			t.Errorf("set 0x%02X: % X, want % X", u, f[:12], want)
		}
		for _, b := range f[12:] {
			if b != 0 {
				t.Fatalf("set 0x%02X: bytes after the action aren't zero: % X", u, f[12:])
			}
		}
	}
}

func TestKeyUsage(t *testing.T) {
	for _, c := range []struct {
		in   Action
		want byte
		ok   bool
	}{
		{Action{0, 0, 0xE6, 0}, 0xE6, true}, // stock
		{Action{0, 0xE7, 0, 0}, 0xE7, true}, // remapped by the app
		{Action{0x0A, 1, 0, 0}, 0, false},   // the Fn key
		{Action{}, 0, false},                // empty
		{Action{0, 0xE1, 0x04, 0}, 0, false},
	} {
		got, ok := KeyUsage(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("KeyUsage(% X) = 0x%02X, %v; want 0x%02X, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
