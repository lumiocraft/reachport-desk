//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pKeybd       = user32.NewProc("keybd_event")
	pLockWS      = user32.NewProc("LockWorkStation")
	pCreateMutex = kernel32.NewProc("CreateMutexW")
	pPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
	pMemStatus   = kernel32.NewProc("GlobalMemoryStatusEx")
	pTick64      = kernel32.NewProc("GetTickCount64")
	pDiskFree    = kernel32.NewProc("GetDiskFreeSpaceExW")
	pSysTimes    = kernel32.NewProc("GetSystemTimes")
)

const createNoWindow = 0x08000000

// hide runs a program with no console window. It deliberately does not set STARTF_USESHOWWINDOW
// with SW_HIDE: that would force the first window the child shows to stay hidden, and the token
// window is exactly such a window.
func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}

func openInEditor(path string) {
	c := exec.Command("notepad.exe", path)
	_ = c.Start()
}

func startDetached(exe string) {
	c := exec.Command(exe)
	c.Dir = filepath.Dir(exe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008 | createNoWindow} // DETACHED_PROCESS
	_ = c.Start()
}

func singleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\ReachportDeskSingleInstance`)
	h, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	_ = h
	return err != syscall.ERROR_ALREADY_EXISTS
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func installAutostart(exe string) error {
	c := exec.Command("reg", "add", runKey, "/v", "ReachportDesk", "/t", "REG_SZ", "/d", `"`+exe+`" --autostart`, "/f")
	hide(c)
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func removeAutostart() error {
	c := exec.Command("reg", "delete", runKey, "/v", "ReachportDesk", "/f")
	hide(c)
	return c.Run()
}

type winPlatform struct {
	self  string
	never []string

	mu        sync.Mutex
	lastCPU   cpuSample
	bright    int
	brightAt  time.Time
	lastTaken time.Time
}

type cpuSample struct {
	idle, total uint64
}

func (p *winPlatform) SetNeverClose(names []string) { p.never = names }

func newPlatform() Platform {
	exe, _ := os.Executable()
	p := &winPlatform{self: strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)), bright: -1}
	p.sampleCPU()
	return p
}

// ps runs a PowerShell script (passed encoded, so no quoting problems). Values that come from
// outside are handed over through environment variables, never pasted into the script.
func ps(script string, env ...string) (string, error) {
	return psRun(60*time.Second, script, env...)
}

func psRun(timeout time.Duration, script string, env ...string) (string, error) {
	pre := "$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue';try{[Console]::OutputEncoding=[Text.Encoding]::UTF8}catch{};"
	u := utf16.Encode([]rune(pre + script))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.Env = append(os.Environ(), env...)
	hide(c)
	var out, er bytes.Buffer
	c.Stdout, c.Stderr = &out, &er
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(er.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(strings.TrimPrefix(out.String(), "\ufeff")), nil
}

func runCmd(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	hide(c)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Test hooks (used only by the automated tests): REACHPORT_DRYRUN=1 makes lock, sleep and
// hibernate do nothing, and REACHPORT_SHUTDOWN_DELAY overrides the shutdown delay in seconds.
func dryRun() bool { return os.Getenv("REACHPORT_DRYRUN") == "1" }

func (p *winPlatform) Lock() error {
	if dryRun() {
		return nil
	}
	r, _, err := pLockWS.Call()
	if r == 0 {
		return err
	}
	return nil
}

func (p *winPlatform) Sleep() error {
	if dryRun() {
		return nil
	}
	// Started and left running: it only returns after the PC wakes up.
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
		"Add-Type -AssemblyName System.Windows.Forms; [void][System.Windows.Forms.Application]::SetSuspendState([System.Windows.Forms.PowerState]::Suspend,$false,$false)")
	hide(c)
	return c.Start()
}

func (p *winPlatform) Hibernate() error {
	if dryRun() {
		return nil
	}
	out, err := runCmd("shutdown", "/h")
	if err != nil {
		return fmt.Errorf("%s (is hibernation enabled? run \"powercfg /hibernate on\" as admin)", out)
	}
	return nil
}

func (p *winPlatform) ShutdownNow(restart bool, delay int) error {
	if v, err := strconv.Atoi(os.Getenv("REACHPORT_SHUTDOWN_DELAY")); err == nil && v > 0 {
		delay = v
	}
	flag := "/s"
	if restart {
		flag = "/r"
	}
	out, err := runCmd("shutdown", flag, "/f", "/t", strconv.Itoa(delay), "/c", "Reachport Desk")
	if err != nil {
		return errors.New(out)
	}
	return nil
}

func (p *winPlatform) AbortShutdown() error {
	out, err := runCmd("shutdown", "/a")
	if err != nil {
		if strings.Contains(out, "1116") {
			return ErrNoShutdown
		}
		return errors.New(out)
	}
	return nil
}

func (p *winPlatform) Screenshot() ([]byte, error) {
	f, err := os.CreateTemp("", "lr-*.jpg")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	f.Close()
	defer os.Remove(path)
	_, err = ps(`
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrDpi { [DllImport("user32.dll")] public static extern bool SetProcessDPIAware(); }'
[void][LrDpi]::SetProcessDPIAware()
$b=[System.Windows.Forms.SystemInformation]::VirtualScreen
$bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height
$g=[System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($b.Left,$b.Top,0,0,$bmp.Size)
$bmp.Save($env:LR_ARG,[System.Drawing.Imaging.ImageFormat]::Jpeg)
$g.Dispose();$bmp.Dispose()`, "LR_ARG="+path)
	if err != nil {
		return nil, fmt.Errorf("%v (a locked screen cannot be captured)", err)
	}
	return os.ReadFile(path)
}

func key(vk byte) {
	pKeybd.Call(uintptr(vk), 0, 0, 0)
	pKeybd.Call(uintptr(vk), 0, 2, 0) // KEYEVENTF_KEYUP
}

func (p *winPlatform) Volume(dir string, steps int) error {
	switch dir {
	case "up":
		for i := 0; i < steps; i++ {
			key(0xAF)
		}
	case "down":
		for i := 0; i < steps; i++ {
			key(0xAE)
		}
	case "mute":
		key(0xAD)
	default:
		return errors.New("unknown volume action")
	}
	return nil
}

func (p *winPlatform) Media(k string) error {
	switch k {
	case "playpause":
		key(0xB3)
	case "next":
		key(0xB0)
	case "prev":
		key(0xB1)
	default:
		return errors.New("unknown media key")
	}
	return nil
}

func (p *winPlatform) ListApps() ([]App, error) {
	out, err := ps(`
$ex=@('explorer','TextInputHost','SearchHost','StartMenuExperienceHost','ShellExperienceHost','LockApp',$env:LR_SELF)
if ($env:LR_NEVER) { $ex += ($env:LR_NEVER -split ',' | Where-Object { $_ -ne '' }) }
$r=@(Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -ne '' -and ($ex -notcontains $_.ProcessName) } | Select-Object Id,ProcessName,MainWindowTitle)
ConvertTo-Json -InputObject $r -Compress`, "LR_SELF="+p.self, "LR_NEVER="+strings.Join(p.never, ","))
	if err != nil {
		return nil, err
	}
	var apps []App
	if err := json.Unmarshal([]byte(out), &apps); err != nil {
		var one App
		if err2 := json.Unmarshal([]byte(out), &one); err2 != nil {
			return nil, fmt.Errorf("could not read app list")
		}
		apps = []App{one}
	}
	return apps, nil
}

func (p *winPlatform) CloseApp(pid int) error {
	_, err := ps(`$p=Get-Process -Id ([int]$env:LR_ARG); [void]$p.CloseMainWindow()`, "LR_ARG="+strconv.Itoa(pid))
	return err
}

func (p *winPlatform) KillApp(pid int) error {
	_, err := ps(`Stop-Process -Id ([int]$env:LR_ARG) -Force`, "LR_ARG="+strconv.Itoa(pid))
	return err
}

func (p *winPlatform) OpenApp(name string) error {
	_, err := ps(`Start-Process -FilePath $env:LR_ARG`, "LR_ARG="+name)
	return err
}

func (p *winPlatform) Brightness() (int, error) {
	v, err := p.readBrightness()
	if err != nil {
		return 0, errors.New("this screen does not support software brightness (laptop panels do, many external monitors don't)")
	}
	p.mu.Lock()
	p.bright, p.brightAt = v, time.Now()
	p.mu.Unlock()
	return v, nil
}

func (p *winPlatform) SetBrightness(pct int) error {
	_, err := ps(`Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightnessMethods | Invoke-CimMethod -MethodName WmiSetBrightness -Arguments @{Timeout=[uint32]1;Brightness=[byte]([int]$env:LR_ARG)} | Out-Null`, "LR_ARG="+strconv.Itoa(pct))
	if err == nil {
		p.mu.Lock()
		p.bright, p.brightAt = pct, time.Now()
		p.mu.Unlock()
	}
	return err
}

type powerStatus struct {
	ACLine, Flag, Percent, Saver byte
	LifeTime, FullLifeTime       uint32
}
type memStatus struct {
	Length, Load                                                               uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage, TotalVirt, AvailVirt, AvailExt uint64
}
type filetime struct{ Lo, Hi uint32 }

func (f filetime) v() uint64 { return uint64(f.Hi)<<32 | uint64(f.Lo) }

func readCPU() cpuSample {
	var i1, k1, u1 filetime
	pSysTimes.Call(uintptr(unsafe.Pointer(&i1)), uintptr(unsafe.Pointer(&k1)), uintptr(unsafe.Pointer(&u1)))
	idle := i1.v()
	total := k1.v() + u1.v() // kernel time includes idle
	return cpuSample{idle: idle, total: total}
}

func (p *winPlatform) sampleCPU() {
	s := readCPU()
	p.mu.Lock()
	p.lastCPU = s
	p.mu.Unlock()
}

// Metrics reads the machine with the same Win32 calls the status message always used.
// CPU is the delta since the previous snapshot, so a 2 second panel poll costs nothing.
func (p *winPlatform) Metrics() Metrics {
	m := Metrics{BatteryPct: -1, BatteryMins: -1, Brightness: p.cachedBrightness()}
	host, _ := os.Hostname()
	m.Host = host

	var pst powerStatus
	if r, _, _ := pPowerStatus.Call(uintptr(unsafe.Pointer(&pst))); r != 0 {
		if pst.Flag != 128 && pst.Percent != 255 {
			m.BatteryPct = int(pst.Percent)
			m.PluggedIn = pst.ACLine == 1
			if pst.LifeTime != 0xFFFFFFFF && !m.PluggedIn {
				m.BatteryMins = int(pst.LifeTime / 60)
			}
		}
	}

	cur := readCPU()
	p.mu.Lock()
	prev := p.lastCPU
	p.lastCPU = cur
	p.mu.Unlock()
	if cur.total > prev.total {
		busy := (cur.total - prev.total) - (cur.idle - prev.idle)
		m.CPUPct = int(math.Round(100 * float64(busy) / float64(cur.total-prev.total)))
		if m.CPUPct < 0 {
			m.CPUPct = 0
		}
		if m.CPUPct > 100 {
			m.CPUPct = 100
		}
	}

	ms := memStatus{}
	ms.Length = uint32(unsafe.Sizeof(ms))
	if r, _, _ := pMemStatus.Call(uintptr(unsafe.Pointer(&ms))); r != 0 {
		m.RAMTotalGB = float64(ms.TotalPhys) / 1e9
		m.RAMUsedGB = float64(ms.TotalPhys-ms.AvailPhys) / 1e9
	}

	var free, total, tf uint64
	drive, _ := syscall.UTF16PtrFromString(`C:\`)
	if r, _, _ := pDiskFree.Call(uintptr(unsafe.Pointer(drive)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&tf))); r != 0 {
		m.DiskFreeGB = float64(free) / 1e9
		m.DiskTotalGB = float64(total) / 1e9
	}

	up, _, _ := pTick64.Call()
	m.UptimeSec = int64(up / 1000)
	return m
}

// cachedBrightness keeps the slow WMI query off the panel's polling path.
func (p *winPlatform) cachedBrightness() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.bright >= 0 && time.Since(p.brightAt) < 20*time.Second {
		return p.bright
	}
	if v, err := p.readBrightness(); err == nil {
		p.bright, p.brightAt = v, time.Now()
	}
	return p.bright
}

func (p *winPlatform) readBrightness() (int, error) {
	out, err := ps(`(Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness | Select-Object -First 1).CurrentBrightness`)
	if err != nil {
		return -1, err
	}
	n, err := strconv.Atoi(out)
	if err != nil {
		return -1, errors.New("this screen does not report its brightness")
	}
	return n, nil
}

// openPanel hands a loopback URL to the desktop's default browser. The panel is
// the program's window: no browser chrome is assumed, the page draws its own frame.
func openPanel(url string) error {
	c := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	hide(c)
	return c.Start()
}

// autostartEnabled reports whether the Windows startup entry is set.
func autostartEnabled() bool {
	out, err := runCmd("reg", "query", runKey, "/v", "ReachportDesk")
	return err == nil && strings.Contains(out, "ReachportDesk")
}

func setAutostart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if on {
		return installAutostart(exe)
	}
	return removeAutostart()
}

func hostName() string {
	h, _ := os.Hostname()
	return h
}
