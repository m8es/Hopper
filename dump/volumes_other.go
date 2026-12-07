//go:build !windows

package dump

import "errors"

func removableVolumes() ([]Volume, error) {
	return nil, errors.New("reading cartridge drives is only built for Windows")
}

func volumeFS(string) string { return "" }
