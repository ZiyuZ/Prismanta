package camera

/*
#cgo LDFLAGS: -lwinusb -lsetupapi -lcfgmgr32 -lole32 -lshell32 -ladvapi32 -lcomctl32
#include "bridge.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WatchVolumes is installed once on Studio's main window, on its owning thread.
func WatchVolumes(window uintptr, changed func()) bool {
	notify := windows.NewCallback(func() uintptr { changed(); return 0 })
	return C.pm_watch_volumes(C.UINT_PTR(window), C.UINT_PTR(notify)) != 0
}

type ServiceState string

const (
	Absent      ServiceState = "absent"
	Storage     ServiceState = "storage"
	Multiple    ServiceState = "multiple"
	NeedsDriver ServiceState = "driver"
	WinUSB      ServiceState = "winusb"
)

type DriverResult string

const (
	DriverReady     DriverResult = "ready"
	DriverCancelled DriverResult = "cancelled"
	DriverRestart   DriverResult = "restart"
)

type Device interface {
	DetectService() (ServiceState, error)
	InstallDriver() (DriverResult, error)
	Activate(Progress, func(Progress)) (Activation, error)
	InspectBody([]byte) (BodyState, error)
	StagePublicKey([]byte, func(Progress)) (Activation, error)
	StagePublicKeyForRestore([]byte, func(Progress)) (Activation, error)
	Eject(string, func(Progress)) error
}

var ErrCleanup = errors.New("driver certificate cleanup failed")
var ErrInterfaceUnavailable = errors.New("cannot open WinUSB interface")

type USB struct {
	folder string
	mu     sync.Mutex
}

func Backend(folder string) *USB { return &USB{folder: folder} }

func (d *USB) log(operation string, result any, err error) {
	if d.folder == "" {
		return
	}
	f, e := os.OpenFile(filepath.Join(d.folder, "usb-watch.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if e == nil {
		defer f.Close()
		fmt.Fprintln(f, time.Now().Format(time.RFC3339), operation, result, err)
	}
}

func (d *USB) InstallDriver() (DriverResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	state, err := d.installDriver()
	d.log("driver", state, err)
	return state, err
}

func (d *USB) Activate(expected Progress, report func(Progress)) (Activation, error) {
	result, err := d.session(expected, false, report)
	d.log("activate", result, err)
	return result, err
}

func (d *USB) Status() (Activation, error) {
	return d.session(Progress{}, true, nil)
}

func (d *USB) InspectBody(pubKeyLE []byte) (result BodyState, err error) {
	err = d.withUSB(func(device *wire) error {
		result, err = runInspectBody(device, time.Sleep, pubKeyLE)
		return err
	})
	d.log("inspect-body", result, err)
	return result, err
}

func (d *USB) StagePublicKey(pubKeyLE []byte, report func(Progress)) (result Activation, err error) {
	err = d.withUSB(func(device *wire) error {
		result, err = runStagePublicKey(device, time.Sleep, pubKeyLE, report)
		return err
	})
	d.log("stage-key", result, err)
	return result, err
}

func (d *USB) StagePublicKeyForRestore(pubKeyLE []byte, report func(Progress)) (result Activation, err error) {
	err = d.withUSB(func(device *wire) error {
		result, err = runStagePublicKeyForRestore(device, time.Sleep, pubKeyLE, report)
		return err
	})
	d.log("stage-key-restore", result, err)
	return result, err
}

// MeasureReads is only called by the explicit usb-read-test CLI command.
func (d *USB) MeasureReads(opts ReadTrialOptions) (result ReadTrial, err error) {
	err = d.withUSB(func(device *wire) error {
		out, in, pkt := device.endpoints()
		if opts.Log != nil {
			opts.Log(fmt.Sprintf("opened WinUSB interface: ep_out=0x%02x ep_in=0x%02x max_packet=%d", out, in, pkt))
		}
		result, err = runReadTrial(device, time.Sleep, opts)
		result.EndpointOut, result.EndpointIn = out, in
		return err
	})
	return result, err
}

func (d *USB) session(expected Progress, inspect bool, report func(Progress)) (result Activation, err error) {
	err = d.withUSB(func(device *wire) error {
		result, err = runSession(device, expected, inspect, time.Sleep, report)
		return err
	})
	return result, err
}

func (d *USB) withUSB(run func(*wire) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	usb := C.pm_open()
	if usb == nil {
		return ErrInterfaceUnavailable
	}
	defer C.pm_close(usb)
	return run(&wire{usb})
}

// Also used by offline fixtures to exercise the same hardware-ID matcher
// as both the Windows device scan and the elevated installer.
func classify(ids []string, service string, problem uint32) int {
	var properties []uint16
	for _, id := range ids {
		value, err := windows.UTF16FromString(id)
		if err != nil {
			return -1
		}
		properties = append(properties, value...)
	}
	properties = append(properties, 0, 0)
	p, err := windows.UTF16PtrFromString(service)
	if err != nil {
		return -1
	}
	return int(C.pm_classify((*C.WCHAR)(unsafe.Pointer(&properties[0])), (*C.WCHAR)(unsafe.Pointer(p)), C.ULONG(problem)))
}
func (d *USB) DetectService() (ServiceState, error) {
	switch C.pm_state() {
	case C.PM_ABSENT:
		return Absent, nil
	case C.PM_STORAGE:
		return Storage, nil
	case C.PM_MULTIPLE:
		return Multiple, nil
	case C.PM_DRIVER:
		return NeedsDriver, nil
	case C.PM_WINUSB:
		return WinUSB, nil
	}
	return "", ErrTarget
}

// DriverError separates the API error from the helper exit status. Summary
// contains no filenames and can be shown in a screenshot.
type DriverError struct {
	Summary string
	cause   error
}

func (e *DriverError) Error() string { return e.Summary + ": " + e.cause.Error() }
func (e *DriverError) Unwrap() error { return e.cause }

func driverCode(n uint32) string { return fmt.Sprintf("%d (0x%08X)", n, n) }
func driverFailure(stage string, err error) error {
	var code windows.Errno
	if errors.As(err, &code) {
		stage += " " + driverCode(uint32(code))
	}
	return &DriverError{stage, err}
}

func driverResult(code uint32, r C.pm_report) error {
	phases := map[C.DWORD]string{
		C.PM_UAC: "ShellExecuteEx/runas", C.PM_WAIT: "Wait/GetExitCodeProcess", C.PM_EXIT: "Helper exit (no report)",
		C.PM_START: "Startup", C.PM_RESOURCE: "Resources", C.PM_CHECK_DEVICE: "Detect", C.PM_DIR: "Staging folder",
		C.PM_INF: "Write INF", C.PM_KEY: "CNG key", C.PM_CERT: "Create certificate", C.PM_SIGN: "Sign CAT",
		C.PM_CAT: "Write CAT", C.PM_ROOT: "ROOT", C.PM_PUBLISHER: "TrustedPublisher",
		C.PM_UPDATE: "UpdateDriverForPlugAndPlayDevicesW", C.PM_VERIFY: "SetupVerifyInfFileW",
		C.PM_CLEAN: "Cleanup", C.PM_DONE: "Helper exit",
	}
	var cause error = windows.Errno(code)
	if code == 0xe0010001 {
		cause = ErrCleanup
	}
	summary := phases[r.phase] + " " + driverCode(code)
	if r.phase >= C.PM_START && (r.phase != C.PM_DONE || uint32(r.returned) != code) {
		summary = "Unexpected exit " + driverCode(code) + " @ " + phases[r.phase]
	}
	if r.failure != 0 {
		api := phases[r.failure] + " " + driverCode(uint32(r.raw))
		if r.phase == C.PM_DONE && uint32(r.returned) == code && uint32(r.raw) == code {
			summary = api
		} else {
			summary = api + "\n" + summary
		}
	}
	if r.verified != 0 {
		summary += "\nSetupVerifyInfFileW " + driverCode(uint32(r.verify))
	}
	if r.publisher_cleanup != 0 {
		summary += "\nRemove TrustedPublisher " + driverCode(uint32(r.publisher_cleanup))
	}
	if r.root_cleanup != 0 {
		summary += "\nRemove ROOT " + driverCode(uint32(r.root_cleanup))
	}
	return &DriverError{summary, cause}
}

// The driver is the only elevated executable. Pin the file through UAC so
// the installer cannot be exchanged between extraction and process start.
func elevateDriver() (status uint32, failure error) {
	stage := "Extract helper"
	defer func() {
		if failure != nil && stage != "" {
			failure = driverFailure(stage, failure)
		}
	}()

	id, err := windows.FindResource(0, windows.ResourceID(10), windows.RT_RCDATA)
	if err != nil {
		return 0, err
	}
	data, err := windows.LoadResourceData(0, id)
	if err != nil {
		return 0, err
	}
	if !bytes.HasPrefix(data, []byte("MZ")) {
		return 0, ErrInvalid
	}
	dir, err := os.MkdirTemp("", "prismanta-")
	if err != nil {
		return 0, err
	}
	defer os.Remove(dir)
	path := filepath.Join(dir, "prismanta-winusb.exe")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer os.Remove(path)
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return 0, err
	}
	stage = "Pin helper"
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, err
	}
	lock := os.NewFile(uintptr(h), path)
	defer lock.Close()
	b, err := io.ReadAll(io.LimitReader(lock, int64(len(data))+1))
	if err != nil || !bytes.Equal(b, data) {
		return 0, ErrTarget
	}
	stage = ""
	var report C.pm_report
	code := uint32(C.pm_elevate((*C.WCHAR)(unsafe.Pointer(p)), &report))
	if report.phase == C.PM_UAC && code == uint32(windows.ERROR_CANCELLED) {
		return code, nil
	}
	if report.phase != C.PM_UAC && report.phase != C.PM_WAIT {
		switch windows.Errno(code) {
		case 0, windows.ERROR_NOT_FOUND, windows.ERROR_SUCCESS_REBOOT_REQUIRED:
			return code, nil
		}
	}
	return code, driverResult(code, report)
}

func (d *USB) installDriver() (DriverResult, error) {
	if C.pm_state() == C.PM_DRIVER {
		code, err := elevateDriver()
		if err != nil {
			return "", err
		}
		switch windows.Errno(code) {
		case windows.ERROR_CANCELLED:
			return DriverCancelled, nil
		case windows.ERROR_SUCCESS_REBOOT_REQUIRED:
			return DriverRestart, nil
		}
	}
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(350 * time.Millisecond) {
		state, _ := d.DetectService()
		if state == WinUSB {
			return DriverReady, nil
		}
		if state == Multiple {
			return "", ErrMultiple
		}
		if state == Storage {
			break
		}
	}
	return "", driverFailure("Detect WinUSB", windows.ERROR_NOT_READY)
}

var ErrEjectBusy = errors.New("storage still in use")

// pm_eject checks the G100D storage parent and physical disk on every
// attempt, and pins both identities across a temporary Windows veto.
func (d *USB) Eject(root string, report func(Progress)) error {
	p, err := windows.UTF16PtrFromString(strings.TrimSuffix(root, "\\"))
	if err != nil {
		return err
	}
	var node, disk C.DWORD
	// Allow exFAT to settle after the last write. A busy volume gets up
	// to five attempts over seven seconds, each with the same device IDs.
	delays := [...]int{1500, 500, 1000, 2000, 2000}
	for i, ms := range delays {
		if report != nil {
			report(Progress{Done: i, Total: len(delays)})
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
		code := windows.Errno(C.pm_eject((*C.WCHAR)(unsafe.Pointer(p)), &node, &disk))
		switch code {
		case 0:
			return nil
		case windows.ERROR_BUSY:
			continue
		case windows.ERROR_DEVICE_NOT_CONNECTED:
			return ErrTarget
		default:
			return code
		}
	}
	return ErrEjectBusy
}

type wire struct{ usb *C.pm_usb }

func (w *wire) packetSize() int { return int(C.pm_packet(w.usb)) }
func (w *wire) endpoints() (out, in byte, packet int) {
	return byte(C.pm_ep_out(w.usb)), byte(C.pm_ep_in(w.usb)), int(C.pm_packet(w.usb))
}

func transferError(code C.DWORD) error {
	switch e := windows.Errno(code); e {
	case 0:
		return nil
	case windows.ERROR_TIMEOUT:
		return fmt.Errorf("%w: %w", ErrTimeout, e)
	default:
		return e
	}
}
func (w *wire) setup(index uint16) error {
	return transferError(C.pm_setup(w.usb, C.USHORT(index)))
}
func (w *wire) send(b []byte) error {
	if len(b) == 0 {
		return ErrInvalid
	}
	return transferError(C.pm_write(w.usb, (*C.BYTE)(&b[0]), C.ULONG(len(b))))
}
func (w *wire) receive(b []byte, ms int) (int, error) {
	if len(b) == 0 {
		return 0, ErrInvalid
	}
	var n C.ULONG
	code := C.pm_read(w.usb, (*C.BYTE)(&b[0]), C.ULONG(len(b)), C.ULONG(ms), &n)
	return int(n), transferError(code)
}
