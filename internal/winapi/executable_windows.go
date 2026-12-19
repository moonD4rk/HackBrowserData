//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var ErrExecutableNotFound = errors.New("browser executable not found")

// ExecutablePath tries the vendor's install locations first, since vendors share names such as browser.exe.
func ExecutablePath(exeName string, fallbacks []string) (string, error) {
	return executablePath(exeName, fallbacks, appPathsLookup, runningProcessPath)
}

func executablePath(exeName string, fallbacks []string, lookupAppPath func(string, registry.Key) (string, error),
	findRunningPath func(string) string,
) (string, error) {
	if exeName == "" {
		return "", fmt.Errorf("%w: no executable name", ErrExecutableNotFound)
	}

	for _, candidate := range fallbacks {
		expanded, err := ExpandEnvString(candidate)
		if err != nil {
			continue
		}
		if fileExists(expanded) {
			return expanded, nil
		}
	}

	if p, err := lookupAppPath(exeName, registry.LOCAL_MACHINE); err == nil {
		return p, nil
	}
	if p, err := lookupAppPath(exeName, registry.CURRENT_USER); err == nil {
		return p, nil
	}

	if p := findRunningPath(exeName); p != "" {
		return p, nil
	}

	return "", fmt.Errorf("%w: %q (no install location, registry miss, no running process)",
		ErrExecutableNotFound, exeName)
}

// runningProcessPath is a best-effort last probe for portable installs missing from App Paths, so it ignores errors.
func runningProcessPath(exeName string) string {
	pids, err := EnumProcesses()
	if err != nil {
		return ""
	}
	for _, pid := range pids {
		if pid == 0 {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		path, err := QueryFullProcessImageName(h)
		_ = windows.CloseHandle(h)
		if err != nil || path == "" {
			continue
		}
		// Compare the leaf only: a substring match on the path would take chrome_proxy.exe for chrome.exe.
		if strings.EqualFold(filepath.Base(path), exeName) {
			return path
		}
	}
	return ""
}

func appPathsLookup(exeName string, root registry.Key) (string, error) {
	sub := `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + exeName
	k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()

	v, _, err := k.GetStringValue("")
	if err != nil {
		return "", err
	}
	v = unquote(v)
	if !fileExists(v) {
		return "", fmt.Errorf("registry path does not exist: %s", v)
	}
	return filepath.Clean(v), nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}
