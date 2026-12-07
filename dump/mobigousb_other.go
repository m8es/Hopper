//go:build !windows

package dump

import "errors"

// ErrNeedAdmin says the system refused the drive to a normal user.
var ErrNeedAdmin = errors.New("only an administrator can use the MobiGo's drive this way")

func openMobiGo() (*MobiGoLink, func(), error) {
	return nil, nil, errors.New("talking to a MobiGo over USB is only built for Windows")
}

func runElevated(args []string) (int, error) {
	return 0, errors.New("not built for this system")
}
