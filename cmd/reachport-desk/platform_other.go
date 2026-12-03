//go:build !windows

package main

import (
	"errors"
	"os"
)

// The non-Windows build exists so the logic, the tests and the panel can run
// anywhere. It refuses to touch the machine.

var errUnsupported = errors.New("Reachport Desk controls Windows only")

type stub struct{}

func newPlatform() Platform         { return stub{} }
func (stub) SetNeverClose([]string) {}

func singleInstance() bool { return true }

func openInEditor(path string) {}

func installAutostart(exe string) error { return errUnsupported }
func removeAutostart() error            { return errUnsupported }

func (stub) Lock() error                 { return errUnsupported }
func (stub) Sleep() error                { return errUnsupported }
func (stub) Hibernate() error            { return errUnsupported }
func (stub) ShutdownNow(bool, int) error { return errUnsupported }
func (stub) AbortShutdown() error        { return errUnsupported }
func (stub) Screenshot() ([]byte, error) { return nil, errUnsupported }
func (stub) Volume(string, int) error    { return errUnsupported }
func (stub) Media(string) error          { return errUnsupported }
func (stub) ListApps() ([]App, error)    { return nil, errUnsupported }
func (stub) CloseApp(int) error          { return errUnsupported }
func (stub) KillApp(int) error           { return errUnsupported }
func (stub) OpenApp(string) error        { return errUnsupported }
func (stub) Brightness() (int, error)    { return 0, errUnsupported }
func (stub) SetBrightness(int) error     { return errUnsupported }
func (stub) Metrics() Metrics            { return Metrics{BatteryPct: -1, Brightness: -1, Host: hostName()} }

func startDetached(exe string) {}

func autostartEnabled() bool     { return false }
func setAutostart(on bool) error { return errUnsupported }

func hostName() string {
	h, _ := os.Hostname()
	return h
}
