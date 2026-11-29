package main

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Both desktop hosts use this file. It contains only a random disconnect
// generation; the key stays in the OS vault. Closing the file releases its lock.
type credentialGate struct{ dir string }
type generation [16]byte

var errCoordination = errors.New("Could not coordinate the local Garmin credential. Check access to the user settings folder and try again.")
var errDisconnected = errors.New("Garmin was disconnected while setup was open. Start Connect Garmin again to reconnect.")

func (g credentialGate) locked(action func(*os.File) error) error {
	dir := g.dir
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return errCoordination
		}
		dir = filepath.Join(base, "Elegin", "Garmin Activities")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errCoordination
	}
	file, err := os.OpenFile(filepath.Join(dir, "credential.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return errCoordination
	}
	defer file.Close()
	if err := lockCredentialFile(file); err != nil {
		return errCoordination
	}
	return action(file)
}

func readGeneration(file *os.File) (stamp generation, err error) {
	n, err := file.ReadAt(stamp[:], 0)
	if n == 0 && errors.Is(err, io.EOF) {
		return generation{}, nil // A new installation, including upgrades from 0.1.0.
	}
	if err != nil {
		return generation{}, errCoordination
	}
	return stamp, nil
}

func (g credentialGate) snapshot() (stamp generation, err error) {
	err = g.locked(func(file *os.File) error {
		var readErr error
		stamp, readErr = readGeneration(file)
		return readErr
	})
	return stamp, err
}

func (g credentialGate) commit(ctx context.Context, started generation, save func() error) error {
	return g.locked(func(file *os.File) error {
		current, err := readGeneration(file)
		if err != nil {
			return err
		}
		if current != started {
			return errDisconnected
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return save()
	})
}

func (g credentialGate) disconnect(remove func() error) error {
	return g.locked(func(file *os.File) error {
		var stamp generation
		rand.Read(stamp[:])
		if _, err := file.WriteAt(stamp[:], 0); err != nil {
			return errCoordination
		}
		if err := file.Sync(); err != nil {
			return errCoordination
		}
		return remove()
	})
}
