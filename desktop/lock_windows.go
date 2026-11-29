package main

import (
	"os"

	"golang.org/x/sys/windows"
)

func lockCredentialFile(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 16, 0, &windows.Overlapped{})
}
