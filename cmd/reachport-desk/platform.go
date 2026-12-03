package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// App is a running program that has a visible window.
type App struct {
	PID   int    `json:"pid"`
	Name  string `json:"name"`
	Title string `json:"title"`
}

var ErrNoShutdown = errors.New("no shutdown is pending")

// Metrics is one cheap snapshot of the machine. It is filled from the same Win32
// calls on every platform that needs it, never from a shell, so the panel can ask
// for it every couple of seconds without loading the machine.
type Metrics struct {
	Host        string  `json:"host"`
	BatteryPct  int     `json:"battery_pct"`  // -1: no battery or unknown
	PluggedIn   bool    `json:"plugged_in"`   //
	BatteryMins int     `json:"battery_mins"` // -1: unknown
	CPUPct      int     `json:"cpu_pct"`
	RAMUsedGB   float64 `json:"ram_used_gb"`
	RAMTotalGB  float64 `json:"ram_total_gb"`
	DiskFreeGB  float64 `json:"disk_free_gb"`
	DiskTotalGB float64 `json:"disk_total_gb"`
	UptimeSec   int64   `json:"uptime_sec"`
	Brightness  int     `json:"brightness"` // -1: no software brightness
}

// Platform is everything Reachport does to the computer. Windows has the real
// implementation; the tests and the demo mode use fakes.
type Platform interface {
	Lock() error
	Sleep() error
	Hibernate() error
	ShutdownNow(restart bool, delaySec int) error
	AbortShutdown() error
	Screenshot() ([]byte, error)
	Volume(dir string, steps int) error // dir: up | down | mute
	Media(key string) error             // playpause | next | prev
	Metrics() Metrics
	ListApps() ([]App, error)
	CloseApp(pid int) error // polite close request (like clicking the X)
	KillApp(pid int) error  // force
	OpenApp(name string) error
	Brightness() (int, error)
	SetBrightness(pct int) error
	SetNeverClose(names []string) // process names that must never be closed
}

// statusText is the one place the machine summary is written, so the Telegram
// message and the control panel never disagree.
func statusText(m Metrics) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Battery  %s\n", batteryText(m))
	fmt.Fprintf(&b, "CPU      %d%%\n", m.CPUPct)
	if m.RAMTotalGB > 0 {
		fmt.Fprintf(&b, "Memory   %.1f of %.1f GB used (%d%%)\n", m.RAMUsedGB, m.RAMTotalGB, int(100*m.RAMUsedGB/m.RAMTotalGB))
	}
	if m.DiskTotalGB > 0 {
		fmt.Fprintf(&b, "Disk C:  %.0f GB free of %.0f GB\n", m.DiskFreeGB, m.DiskTotalGB)
	}
	fmt.Fprintf(&b, "Uptime   %s", shortDuration(time.Duration(m.UptimeSec)*time.Second))
	return b.String()
}

func batteryText(m Metrics) string {
	switch {
	case m.BatteryPct < 0:
		return "no battery (desktop or unknown)"
	case m.PluggedIn && m.BatteryPct == 100:
		return "100%, fully charged"
	case m.PluggedIn:
		return fmt.Sprintf("%d%%, charging", m.BatteryPct)
	case m.BatteryMins > 0:
		return fmt.Sprintf("%d%%, %s left", m.BatteryPct, shortDuration(time.Duration(m.BatteryMins)*time.Minute))
	default:
		return fmt.Sprintf("%d%%, on battery", m.BatteryPct)
	}
}

func shortDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}
