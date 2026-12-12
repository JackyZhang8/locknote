//go:build !windows

package core

import (
	"golang.org/x/sys/unix"
	"os"
)

func lockVault(file *os.File) error {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if err == unix.EWOULDBLOCK {
		return ErrVaultBusy
	}
	return err
}
