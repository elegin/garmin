package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// Only fixed UI code is supplied on the command line. The password box writes
// to a private child-process pipe, never to the MCP process's stdout.
func dialog(ctx context.Context, script string, message string) (string, error) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-Command",
		"$ErrorActionPreference='Stop'; Add-Type -AssemblyName System.Windows.Forms; "+script)
	// Suppress the PowerShell console. HideWindow also hides the first GUI
	// window it creates, leaving ShowDialog waiting for input out of sight.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "GARMIN_DIALOG_MESSAGE="+message)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func promptKey(ctx context.Context) (string, error) {
	return parseKeyDialog(dialog(ctx, keyFormScript, ""))
}

const keyFormScript = `
[Windows.Forms.Application]::EnableVisualStyles()
$form = New-Object Windows.Forms.Form
$form.Text = 'Connect Garmin'
$form.ClientSize = '460,164'
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.TopMost = $true
$label = New-Object Windows.Forms.Label
$label.Location = '16,12'
$label.Size = '430,36'
$label.Text = 'Paste your Garmin Personal API key. It will be saved in Windows Credential Manager for Claude and Codex on this computer.'
$link = New-Object Windows.Forms.LinkLabel
$link.Location = '16,50'
$link.Size = '420,20'
$link.Text = 'Get or manage your key in Garmin Connect'
$link.Add_LinkClicked({ Start-Process 'https://connect.garmin.com/app/settings/personalApiToken' })
$box = New-Object Windows.Forms.TextBox
$box.Location = '16,77'
$box.Width = 428
$box.UseSystemPasswordChar = $true
$save = New-Object Windows.Forms.Button
$save.Text = 'Save and connect'
$save.Location = '234,119'
$save.Size = '124,30'
$save.DialogResult = 'OK'
$cancel = New-Object Windows.Forms.Button
$cancel.Text = 'Cancel'
$cancel.Location = '364,119'
$cancel.Size = '80,30'
$cancel.DialogResult = 'Cancel'
$form.Controls.AddRange(@($label,$link,$box,$save,$cancel))
$form.AcceptButton = $save
$form.CancelButton = $cancel
$form.Add_Shown({ $box.Focus() | Out-Null })
if ($form.ShowDialog() -eq 'OK') { [Console]::Out.Write('key:' + $box.Text) } else { [Console]::Out.Write('cancel') }
$form.Dispose()`

func showMessage(message string) {
	_, _ = dialog(context.Background(), `[void][Windows.Forms.MessageBox]::Show($env:GARMIN_DIALOG_MESSAGE,'Garmin Activities')`, message)
}

func confirmForget(ctx context.Context) (bool, error) {
	result, err := dialog(ctx, `[Console]::Out.Write([Windows.Forms.MessageBox]::Show($env:GARMIN_DIALOG_MESSAGE,'Disconnect Garmin','YesNo','Question','Button2'))`,
		"Remove the saved Garmin key for both Claude and Codex on this computer?")
	if err != nil || (result != "Yes" && result != "No") {
		return false, errDialogUnavailable
	}
	return result == "Yes", nil
}
