package main

import (
	"context"
	"os"
	"testing"
	"time"
)

// Exercise the real PowerShell startup flags and the real password form on an
// interactive Windows desktop. Submit a fixture through this form's Save button.
func TestWindowsKeyFormIsVisible(t *testing.T) {
	if os.Getenv("GARMIN_TEST_WINDOWS_DIALOG") != "1" {
		t.Skip("set GARMIN_TEST_WINDOWS_DIALOG=1 on an interactive Windows desktop")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	const check = `
$signature = '[DllImport(' + [char]34 + 'user32.dll' + [char]34 + ')] public static extern bool IsWindowVisible(IntPtr hWnd);'
Add-Type -Namespace GarminTest -Name User32 -MemberDefinition $signature
$timer = New-Object Windows.Forms.Timer
$timer.Interval = 250
$timer.Add_Tick({
    $timer.Stop()
    if ([GarminTest.User32]::IsWindowVisible($form.Handle) -and $box.UseSystemPasswordChar) {
        $box.Text = 'synthetic-window-fixture'
        $save.PerformClick()
    } else {
        $form.Close()
    }
})
$timer.Start()
`
	key, err := parseKeyDialog(dialog(ctx, check+keyFormScript, ""))
	if err != nil || key != "synthetic-window-fixture" {
		t.Fatalf("the visible masked form did not submit the test value: %v", err)
	}
}
