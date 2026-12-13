//go:build !windows && !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly

package legioncli

import (
	"errors"
	"os"
)

func claimSetupLock(*os.File) error { return errors.New("host repair lock unsupported") }
