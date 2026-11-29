package main

import (
	"context"
	"errors"
	"strings"

	"github.com/zalando/go-keyring"
)

const vaultService = "Garmin Activities Desktop"
const vaultAccount = "personal-api-key"
const settingsURL = "https://connect.garmin.com/app/settings/personalApiToken"

var errDialogCanceled = errors.New("Dialog canceled")
var errDialogUnavailable = errors.New("Could not open the private Garmin window. Retry in a local desktop chat and check that your app can display desktop dialogs.")

type desktopConnection struct {
	gate    credentialGate
	prompt  func(context.Context) (string, error)
	confirm func(context.Context) (bool, error)
	save    func(string) error
	remove  func() error
}

func localConnection() desktopConnection {
	return desktopConnection{prompt: promptKey, confirm: confirmForget, save: storeKey, remove: removeKey}
}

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
	return save(key)
}

func storeKey(key string) error {
	if err := keyring.Set(vaultService, vaultAccount, key); err != nil {
		return errors.New("Could not save the key in your operating system credential store.")
	}
	saved, err := readSavedKey()
	if err != nil || saved != key {
		return errors.New("Could not verify the saved key in your operating system credential store.")
	}
	return nil
}

func removeKey() error {
	err := keyring.Delete(vaultService, vaultAccount)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("Could not remove the saved Garmin key from the operating system credential store.")
	}
	return nil
}

// The prompt writes only to a private pipe. Return fixed messages to the chat,
// including on process failures whose diagnostics could contain user input.
func (c desktopConnection) connect(ctx context.Context, api garminAPI) (message, error) {
	started, err := c.gate.snapshot()
	if err != nil {
		return message{}, err
	}
	key, err := c.prompt(ctx)
	if errors.Is(err, errDialogCanceled) {
		return message{"Garmin setup canceled."}, nil
	}
	if err != nil {
		return message{}, errDialogUnavailable
	}
	err = saveVerified(ctx, key, api, func(value string) error {
		return c.gate.commit(ctx, started, func() error { return c.save(value) })
	})
	if err != nil {
		return message{}, err
	}
	return message{"Garmin connected. The key is saved on this computer."}, nil
}

func (c desktopConnection) disconnect(ctx context.Context) (message, error) {
	confirmed, err := c.confirm(ctx)
	if err != nil {
		return message{}, errDialogUnavailable
	}
	if !confirmed {
		return message{"Garmin disconnect canceled."}, nil
	}
	if err := c.gate.disconnect(c.remove); err != nil {
		return message{}, err
	}
	return message{"Disconnected. The saved key was removed for both desktop plugins on this computer."}, nil
}

func parseKeyDialog(output string, err error) (string, error) {
	if err != nil {
		return "", errDialogUnavailable
	}
	if output == "cancel" {
		return "", errDialogCanceled
	}
	key, ok := strings.CutPrefix(output, "key:")
	if !ok {
		return "", errDialogUnavailable
	}
	return key, nil
}
