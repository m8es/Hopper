//go:build !windows

package dump

import "errors"

// CDDrives lists CD/DVD drives (Windows only for now).
func CDDrives() ([]Volume, error) {
	return nil, errors.New("reading discs is only built for Windows")
}

// Disc is a data CD opened for reading.
type Disc struct {
	Sectors int64
	Tracks  int
}

// OpenDisc opens the disc in a drive (Windows only for now).
func OpenDisc(string) (*Disc, error) {
	return nil, errors.New("reading discs is only built for Windows")
}

// ReadAt reads sectors.
func (d *Disc) ReadAt([]byte, int64) (int, error) { return 0, errors.New("not built") }

// Close lets the drive go.
func (d *Disc) Close() error { return nil }
