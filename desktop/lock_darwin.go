package main

import (
	"os"

	"golang.org/x/sys/unix"
)

func lockCredentialFile(file *os.File) error {
	for {
		err := unix.Flock(int(file.Fd()), unix.LOCK_EX)
		if err != unix.EINTR {
			return err
		}
	}
}
