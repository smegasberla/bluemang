package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// BlueZ forgets a device as soon as it is out of range and was never paired, so
// a scan that found the earbuds ten minutes ago is useless by the time you want
// to fix them. Everything a scan or list sees is written here, which keeps names,
// addresses and icons available offline, across reboots and across adapter power
// cycles.

// KnownDevice is what is remembered about a device that is not currently visible.
type KnownDevice struct {
	Address  string    `json:"address"`
	Name     string    `json:"name"`
	Icon     string    `json:"icon"`
	Paired   bool      `json:"paired"`
	LastSeen time.Time `json:"last_seen"`
}

// storePath lives in XDG_STATE_HOME rather than the cache: this data is meant to
// survive "rm -rf ~/.cache" and a reboot.
func storePath() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "bluemang", "known-devices.json"), nil
}

func loadStore() []KnownDevice {
	path, err := storePath()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []KnownDevice
	if err := json.Unmarshal(data, &list); err != nil {
		return nil
	}
	return list
}

func saveStore(list []KnownDevice) error {
	path, err := storePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].LastSeen.After(list[j].LastSeen)
	})
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// remember records devices that are visible now, keeping anything older. It is
// called after a scan and after a list, so a single sighting is enough.
func remember(devices []Device) error {
	if len(devices) == 0 {
		return nil
	}
	now := time.Now()
	list := loadStore()
	byAddress := make(map[string]int, len(list))
	for i, k := range list {
		byAddress[normaliseMAC(k.Address)] = i
	}
	for _, d := range devices {
		mac := normaliseMAC(d.Address)
		if mac == "" {
			continue
		}
		entry := KnownDevice{
			Address:  mac,
			Name:     d.DisplayName(),
			Icon:     d.Icon,
			Paired:   d.Paired || d.Bonded,
			LastSeen: now,
		}
		if i, ok := byAddress[mac]; ok {
			// A device in range right now is the authority on its own name and
			// pairing state, so the fresh values win over the remembered ones.
			list[i] = entry
			continue
		}
		byAddress[mac] = len(list)
		list = append(list, entry)
	}
	return saveStore(list)
}

// knownDevices returns the store as Device values, so the same table renderer
// and the same name matching work for them. Path stays empty, which is how the
// rest of the program tells that BlueZ has no object for this device.
func knownDevices() []Device {
	var out []Device
	for _, k := range loadStore() {
		out = append(out, Device{
			Address: k.Address,
			Alias:   k.Name,
			Icon:    k.Icon,
			Paired:  k.Paired,
			Bonded:  k.Paired,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Paired != out[j].Paired {
			return out[i].Paired
		}
		return strings.ToLower(out[i].DisplayName()) < strings.ToLower(out[j].DisplayName())
	})
	return out
}

// findKnown matches a MAC, a full name, or a unique part of a name, the same
// way the live list does, so "bluemang known rm soundcore" works.
func findKnown(query string) (KnownDevice, bool) {
	want := normaliseMAC(query)
	lower := strings.ToLower(strings.TrimSpace(query))
	list := loadStore()

	for _, k := range list {
		if normaliseMAC(k.Address) == want {
			return k, true
		}
	}
	for _, k := range list {
		if strings.ToLower(k.Name) == lower {
			return k, true
		}
	}
	// Only a name search can be partial, and a number is never a name search:
	// "2" must not pick whichever device happens to have a 2 in its name.
	if _, err := parseIndex(lower); err == nil {
		return KnownDevice{}, false
	}
	var partial []KnownDevice
	for _, k := range list {
		if strings.Contains(strings.ToLower(k.Name), lower) {
			partial = append(partial, k)
		}
	}
	if len(partial) == 1 {
		return partial[0], true
	}
	return KnownDevice{}, false
}

func forgetKnown(address string) error {
	mac := normaliseMAC(address)
	list := loadStore()
	kept := make([]KnownDevice, 0, len(list))
	for _, k := range list {
		if normaliseMAC(k.Address) != mac {
			kept = append(kept, k)
		}
	}
	return saveStore(kept)
}

func clearKnown() error {
	return saveStore(nil)
}

// knownForResolve turns a remembered entry into a Device, so a name resolves even
// when BlueZ has forgotten the device entirely.
func knownForResolve(query string) (Device, bool) {
	// A number always means the remembered row with that number. Without this,
	// "fix 2" fell through to name matching and "2" matched "XP-2200 Series".
	if n, err := parseIndex(query); err == nil {
		list := knownDevices()
		if n >= 1 && n <= len(list) {
			return list[n-1], true
		}
		return Device{}, false
	}
	k, ok := findKnown(query)
	if !ok {
		// Fall back to the same fuzzy matching the live list uses.
		pool := knownDevices()
		if d, err := (&Bluez{}).Resolve(query, pool); err == nil {
			return d, true
		}
		return Device{}, false
	}
	return Device{Address: k.Address, Alias: k.Name, Icon: k.Icon, Paired: k.Paired, Bonded: k.Paired}, true
}
