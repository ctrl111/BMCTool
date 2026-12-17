//go:build windows

package app

import (
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// ensureElevated relaunches the process with a UAC elevation prompt when needed.
func ensureElevated() {
	if isElevated() {
		return
	}
	exe, err := os.Executable()
	if err != nil || exe == "" {
		return
	}
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return
	}
	file, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return
	}
	cwd, err := syscall.UTF16PtrFromString("")
	if err != nil {
		return
	}
	param, err := syscall.UTF16PtrFromString(joinArgs(os.Args[1:]))
	if err != nil {
		return
	}
	// SW_SHOWNORMAL = 1
	if err := windows.ShellExecute(0, verb, file, param, cwd, 1); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func isElevated() bool {
	var token windows.Token
	err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token)
	if err != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

func joinArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "" {
			out = append(out, `""`)
			continue
		}
		if strings.IndexAny(a, " \t\"") >= 0 {
			out = append(out, `"`+strings.ReplaceAll(a, `"`, `\"`)+`"`)
			continue
		}
		out = append(out, a)
	}
	return strings.Join(out, " ")
}
