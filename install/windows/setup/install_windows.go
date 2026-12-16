package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\OwnshipCLI`

func installDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ownship")
}

func install() error {
	dir := installDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cli := cliAMD64
	if nativeARM64() {
		cli = cliARM64
	}
	exe := filepath.Join(dir, "ownship.exe")
	if err := writeGzipped(exe, cli); err != nil {
		return fmt.Errorf("could not write ownship.exe: %w", err)
	}
	if err := writeGzipped(filepath.Join(dir, "uninstall.exe"), uninstaller); err != nil {
		return fmt.Errorf("could not write the uninstaller: %w", err)
	}
	if err := editUserPath(dir, true); err != nil {
		return fmt.Errorf("could not add ownship to your PATH: %w", err)
	}
	return register(dir, exe)
}

func uninstall() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if err := editUserPath(dir, false); err != nil {
		return fmt.Errorf("could not take ownship off your PATH: %w", err)
	}
	// ownship update moves the binary it replaced to .old.
	for _, name := range []string{"ownship.exe", "ownship.exe.old"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("could not remove %s: is ownship still running? (%w)", name, err)
		}
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// scheduleSelfDelete removes the uninstaller and its folder once this process has exited.
func scheduleSelfDelete() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command("cmd.exe")
	// Raw, because Go's argument quoting (\") is not what cmd.exe parses.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       fmt.Sprintf(`cmd.exe /c ping -n 3 127.0.0.1 >nul & del /f /q "%s" & rmdir "%s"`, exe, filepath.Dir(exe)),
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	cmd.Dir = os.TempDir()
	_ = cmd.Start()
}

// writeGzipped replaces path; a running ownship.exe can be renamed but not overwritten.
func writeGzipped(path string, gz []byte) error {
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if _, err := os.Stat(path); err == nil {
		_ = os.Remove(path + ".old")
		if err := os.Rename(path, path+".old"); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	_ = os.Remove(path + ".old")
	return nil
}

func nativeARM64() bool {
	var process, native uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native); err != nil {
		return false
	}
	return native == 0xAA64 // IMAGE_FILE_MACHINE_ARM64
}

// editUserPath keeps PATH a REG_EXPAND_SZ, so entries like %USERPROFILE%\bin still expand.
func editUserPath(dir string, add bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	current, _, err := k.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	clean := strings.TrimRight(dir, `\`)
	var parts []string
	for _, p := range strings.Split(current, ";") {
		if p != "" && !strings.EqualFold(strings.TrimRight(p, `\`), clean) {
			parts = append(parts, p)
		}
	}
	if add {
		parts = append(parts, clean)
	}
	if err := k.SetExpandStringValue("Path", strings.Join(parts, ";")); err != nil {
		return err
	}
	broadcastEnvironment()
	return nil
}

// Tells Explorer, and terminals opened from it, to read the new PATH.
func broadcastEnvironment() {
	env, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	procSendMessageTimeout.Call(0xffff, 0x001A, 0, uintptr(unsafe.Pointer(env)), 0x0002, 5000, uintptr(unsafe.Pointer(&result)))
}

func register(dir, exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	uninstallExe := filepath.Join(dir, "uninstall.exe")
	size := uint32(0)
	if fi, err := os.Stat(exe); err == nil {
		size = uint32(fi.Size() / 1024)
	}
	for name, value := range map[string]string{
		"DisplayName":     "Ownship CLI",
		"DisplayVersion":  version,
		"Publisher":       "Ownship",
		"URLInfoAbout":    "https://docs.ownship.dev/tools/cli",
		"DisplayIcon":     uninstallExe,
		"InstallLocation": dir,
		"UninstallString": `"` + uninstallExe + `"`,
	} {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for name, value := range map[string]uint32{"NoModify": 1, "NoRepair": 1, "EstimatedSize": size} {
		if err := k.SetDWordValue(name, value); err != nil {
			return err
		}
	}
	return nil
}
