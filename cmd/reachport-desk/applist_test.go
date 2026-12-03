package main

import (
	"strings"
	"testing"
)

// The app list must never offer the NVIDIA overlay helpers as closeable, and
// it must not list hidden windows. Both rules live in the PowerShell query, so
// the test pins the query itself; it runs on every platform.
func TestAppListExcludesNVIDIAOverlayAndHiddenWindows(t *testing.T) {
	for _, name := range []string{"NVIDIA Overlay", "NVIDIA Share", "nvsphelper", "nvsphelper64"} {
		if !strings.Contains(listAppsScript, "'"+name+"'") {
			t.Errorf("the app list must exclude %q", name)
		}
	}
	if !strings.Contains(listAppsScript, "[LrVis]::IsWindowVisible($_.MainWindowHandle)") {
		t.Error("the app list must drop windows that are not visible")
	}
	if !strings.Contains(listAppsScript, "$env:LR_NEVER") {
		t.Error("the user's never_close list must still be appended")
	}
	if !strings.Contains(listAppsScript, "$env:LR_SELF") {
		t.Error("this program must still exclude itself")
	}
}
