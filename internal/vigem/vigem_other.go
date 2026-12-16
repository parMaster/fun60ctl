//go:build !windows

package vigem

// Pad is a virtual Xbox 360 pad. Outside Windows it can't be opened.
type Pad struct{}

// Open returns ErrUnsupported outside Windows.
func Open(Kind) (*Pad, error) { return nil, ErrUnsupported }

// Update does nothing outside Windows.
func (*Pad) Update(Report) error { return ErrUnsupported }

// Close does nothing outside Windows.
func (*Pad) Close() error { return nil }
