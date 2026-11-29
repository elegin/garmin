package main

import (
	"context"
	"os/exec"
	"strings"
)

func promptKey(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", `activate
try
	set response to display dialog "Paste your Garmin Personal API key. It will be saved in your login Keychain for Claude and Codex on this Mac." default answer "" with hidden answer buttons {"Cancel", "Save and connect"} default button "Save and connect" cancel button "Cancel" with title "Connect Garmin"
	return "key:" & (text returned of response)
on error number -128
	return "cancel"
end try`).Output()
	return parseKeyDialog(strings.TrimSpace(string(out)), err)
}

func showMessage(message string) {
	_ = exec.Command("/usr/bin/osascript", "-e", `on run argv
activate
display dialog (item 1 of argv) buttons {"OK"} default button "OK" with title "Garmin Activities"
end run`, message).Run()
}

func confirmForget(ctx context.Context) (bool, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", `activate
try
	display dialog "Remove the saved Garmin key for both Claude and Codex on this Mac?" buttons {"Cancel","Remove"} default button "Cancel" cancel button "Cancel" with title "Disconnect Garmin"
	return "remove"
on error number -128
	return "cancel"
end try`).Output()
	result := strings.TrimSpace(string(out))
	if err != nil || (result != "remove" && result != "cancel") {
		return false, errDialogUnavailable
	}
	return result == "remove", nil
}
