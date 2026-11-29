package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/zalando/go-keyring"
)

const vaultService = "Garmin Activities Desktop"
const vaultAccount = "personal-api-key"
const settingsURL = "https://connect.garmin.com/app/settings/personalApiToken"

func readSavedKey() (string, error) {
	key, err := keyring.Get(vaultService, vaultAccount)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("Could not open the operating system credential store.")
	}
	return key, nil
}

func saveVerified(ctx context.Context, input string, api garminAPI, save func(string) error) error {
	key := strings.TrimSpace(input)
	if len(key) == 0 || len(key) > 2560 || strings.IndexFunc(key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return errors.New("Enter the Personal API key shown by Garmin Connect.")
	}
	if _, err := api.token(ctx, key); err != nil {
		return err
	}
	if err := save(key); err != nil {
		return errors.New("Could not save the key in your operating system credential store.")
	}
	return nil
}

// The native dialog runs independently of the MCP request timeout. Its secret
// output is private to this process. Only the launch status goes over MCP.
func launchDialog(mode string) error {
	path, err := os.Executable()
	if err != nil {
		return errors.New("Could not locate the desktop helper.")
	}
	cmd := exec.Command(path, mode)
	if err := cmd.Start(); err != nil {
		return errors.New("Could not open the Garmin desktop window.")
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func runSetup() {
	key, err := promptKey()
	if err != nil || key == "" {
		return
	}
	err = saveVerified(context.Background(), key, newAPI(), func(value string) error {
		if err := keyring.Set(vaultService, vaultAccount, value); err != nil {
			return err
		}
		saved, err := readSavedKey()
		if err != nil || saved != value {
			return errors.New("Could not verify the saved key.")
		}
		return nil
	})
	if err != nil {
		showMessage(err.Error())
		return
	}
	showMessage("Garmin connected. You can return to your chat.")
}

func runDisconnect() {
	if !confirmForget() {
		return
	}
	err := keyring.Delete(vaultService, vaultAccount)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		showMessage("Could not remove the saved key.")
		return
	}
	showMessage("The saved key has been removed for both desktop plugins on this computer. You can also revoke it in Garmin Connect.")
}
