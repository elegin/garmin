package main

import (
	"os/exec"
	"strings"
)

func promptKey() (string, error) {
	out, err := exec.Command("/usr/bin/osascript", "-e", `activate
return text returned of (display dialog "Paste your Garmin Personal API key. It will be saved in your login Keychain for Claude and Codex on this Mac." default answer "" with hidden answer buttons {"Cancel", "Save and connect"} default button "Save and connect" cancel button "Cancel" with title "Connect Garmin")`).Output()
	return strings.TrimSpace(string(out)), err
}

func showMessage(message string) {
	_ = exec.Command("/usr/bin/osascript", "-e", `on run argv
activate
display dialog (item 1 of argv) buttons {"OK"} default button "OK" with title "Garmin Activities"
end run`, message).Run()
}

func confirmForget() bool {
	return exec.Command("/usr/bin/osascript", "-e", `activate
display dialog "Remove the saved Garmin key for both Claude and Codex on this Mac?" buttons {"Cancel","Remove"} default button "Cancel" cancel button "Cancel" with title "Disconnect Garmin"`).Run() == nil
}
