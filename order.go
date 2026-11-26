package main

import (
	"os"
	"path/filepath"
	"strings"
)

// The numbers shown in a list are remembered so that a follow-up command like
// "bluemang connect 2" still means the device the user just looked at, even
// though the list is re-sorted (connected devices first) between the two
// commands.

func numberingFile() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "bluemang", "last-list"), nil
}

func saveNumbering(devices []Device) {
	path, err := numberingFile()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	var sb strings.Builder
	for _, d := range devices {
		sb.WriteString(d.Address)
		sb.WriteString("\n")
	}
	_ = os.WriteFile(path, []byte(sb.String()), 0o644)
}

func loadNumbering() []string {
	path, err := numberingFile()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var addrs []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			addrs = append(addrs, line)
		}
	}
	return addrs
}

// deviceAtIndex looks up a number against the remembered list first, so the
// number keeps meaning what it meant when it was printed.
func deviceAtIndex(n int, pool []Device) (Device, bool) {
	addrs := loadNumbering()
	if n < 1 || n > len(addrs) {
		return Device{}, false
	}
	want := normaliseMAC(addrs[n-1])
	for _, d := range pool {
		if normaliseMAC(d.Address) == want {
			return d, true
		}
	}
	return Device{}, false
}
