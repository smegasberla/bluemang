package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// withTempState points the store at a throwaway directory for one test.
func withTempState(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
}

func TestStoreStartsEmpty(t *testing.T) {
	withTempState(t)
	if list := loadStore(); len(list) != 0 {
		t.Fatalf("expected an empty store, got %d entries", len(list))
	}
	if devs := knownDevices(); len(devs) != 0 {
		t.Fatalf("expected no known devices, got %d", len(devs))
	}
}

func TestRememberKeepsScannedDevices(t *testing.T) {
	withTempState(t)
	err := remember([]Device{
		{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i", Icon: "audio-card", Paired: true},
		{Address: "64:E7:D8:44:19:A3", Alias: "[TV] Samsung", Icon: "video-display"},
	})
	if err != nil {
		t.Fatal(err)
	}

	list := loadStore()
	if len(list) != 2 {
		t.Fatalf("expected 2 remembered devices, got %d", len(list))
	}
	k, ok := findKnown("A4:C1:39:41:ED:1A")
	if !ok {
		t.Fatal("the earbuds were not remembered")
	}
	if k.Name != "soundcore P31i" {
		t.Errorf("name is %q", k.Name)
	}
	if !k.Paired {
		t.Error("pairing state should be remembered")
	}
	if time.Since(k.LastSeen) > time.Minute {
		t.Errorf("last seen was not stamped: %v", k.LastSeen)
	}
}

func TestRememberSurvivesBluezForgettingTheDevice(t *testing.T) {
	withTempState(t)
	// A successful scan, then the earbuds go back in the case and BlueZ drops
	// them. The next scan finds nothing, and the store must keep them anyway.
	_ = remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"}})
	_ = remember(nil)

	if _, ok := findKnown("soundcore"); !ok {
		t.Fatal("an empty scan must not wipe the remembered devices")
	}
}

func TestRememberUpdatesRatherThanDuplicates(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "old name"}})
	_ = remember([]Device{{Address: "a4:c1:39:41:ed:1a", Alias: "soundcore P31i", Paired: true}})

	list := loadStore()
	if len(list) != 1 {
		t.Fatalf("expected one entry after two sightings, got %d", len(list))
	}
	if list[0].Name != "soundcore P31i" {
		t.Errorf("the fresher name should win, got %q", list[0].Name)
	}
	if !list[0].Paired {
		t.Error("the fresher pairing state should win")
	}
}

func TestKnownDevicesResolveByName(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i", Paired: true}})

	d, ok := knownForResolve("soundcore")
	if !ok {
		t.Fatal("a remembered name should resolve")
	}
	if d.Address != "A4:C1:39:41:ED:1A" {
		t.Errorf("resolved to %q", d.Address)
	}
	if d.Path != "" {
		t.Error("a remembered device must have no D-Bus path, that is how callers know to look for it")
	}
	if !d.Paired {
		t.Error("the remembered pairing state was lost")
	}
}

func TestKnownDevicesResolveByNumber(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{
		{Address: "64:E7:D8:44:19:A3", Alias: "TV"},
		{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"},
	})
	devs := knownDevices()
	if len(devs) != 2 {
		t.Fatalf("got %d devices", len(devs))
	}
}

func TestForgetKnownRemovesOne(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{
		{Address: "64:E7:D8:44:19:A3", Alias: "TV"},
		{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"},
	})
	if err := forgetKnown("a4:c1:39:41:ed:1a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := findKnown("soundcore"); ok {
		t.Error("the earbuds should be gone from the store")
	}
	if _, ok := findKnown("64:E7:D8:44:19:A3"); !ok {
		t.Error("the other device should still be remembered")
	}
}

func TestClearKnown(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"}})
	if err := clearKnown(); err != nil {
		t.Fatal(err)
	}
	if list := loadStore(); len(list) != 0 {
		t.Errorf("expected an empty store, got %d entries", len(list))
	}
}

func TestStorePathHonoursXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	path, err := storePath()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(path)) != dir {
		t.Errorf("store path %q is not under %q", path, dir)
	}
	if filepath.Base(path) != "known-devices.json" {
		t.Errorf("unexpected file name %q", path)
	}
}

func TestStoreSurvivesBrokenFile(t *testing.T) {
	withTempState(t)
	path, _ := storePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if list := loadStore(); len(list) != 0 {
		t.Errorf("a corrupt store should read as empty, got %d", len(list))
	}
	// And a later write must be able to repair it.
	if err := remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"}}); err != nil {
		t.Fatal(err)
	}
	if _, ok := findKnown("soundcore"); !ok {
		t.Error("the store did not recover from a corrupt file")
	}
}

func TestFormatLastSeen(t *testing.T) {
	cases := map[time.Duration]string{
		30 * time.Second: "just now",
		5 * time.Minute:  "5m ago",
		3 * time.Hour:    "3h ago",
		50 * time.Hour:   "2d ago",
	}
	for ago, want := range cases {
		if got := formatLastSeen(time.Now().Add(-ago)); got != want {
			t.Errorf("%v ago formatted as %q, want %q", ago, got, want)
		}
	}
	if got := formatLastSeen(time.Time{}); got != "unknown" {
		t.Errorf("zero time formatted as %q", got)
	}
}

func TestKnownNumberIsNotANameMatch(t *testing.T) {
	withTempState(t)
	// "2" appears inside "XP-2200 Series", which used to make "fix 2" target the
	// wrong device as soon as the live list did not have that number.
	_ = remember([]Device{
		{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i", Paired: true},
		{Address: "64:E7:D8:44:19:A3", Alias: "[TV] Samsung", Paired: true},
		{Address: "FA:25:51:4B:7F:4A", Alias: "XP-2200 Series"},
	})

	d, ok := knownForResolve("3")
	if !ok {
		t.Fatal("remembered number 3 should resolve")
	}
	if d.Address != "FA:25:51:4B:7F:4A" {
		t.Errorf("number 3 resolved to %q, want the XP-2200 row", d.Address)
	}

	// Whatever order the list is printed in, the number has to match that order.
	want := knownDevices()
	for i, expect := range want {
		d, ok := knownForResolve(strconv.Itoa(i + 1))
		if !ok {
			t.Fatalf("number %d did not resolve", i+1)
		}
		if d.Address != expect.Address {
			t.Errorf("number %d resolved to %q, but row %d is %q", i+1, d.Address, i+1, expect.Address)
		}
	}

	if _, ok := knownForResolve("9"); ok {
		t.Error("an out of range number must not fall through to name matching")
	}
}

func TestFindKnownIgnoresNumbers(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{{Address: "FA:25:51:4B:7F:4A", Alias: "XP-2200 Series"}})
	if _, ok := findKnown("2"); ok {
		t.Error("a bare number must not match a device name by substring")
	}
	if _, ok := findKnown("XP-2200"); !ok {
		t.Error("a partial name should still match")
	}
}
