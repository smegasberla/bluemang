package main

import (
	"os"
	"path/filepath"
	"testing"
)

func withTempCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
}

func TestNumberingRoundTrip(t *testing.T) {
	withTempCache(t)
	devices := sample()
	saveNumbering(devices)

	got := loadNumbering()
	if len(got) != len(devices) {
		t.Fatalf("loaded %d addresses, want %d", len(got), len(devices))
	}
	if got[1] != "AA:BB:CC:DD:EE:02" {
		t.Errorf("second entry is %q", got[1])
	}
}

func TestNumberStaysStableWhenOrderChanges(t *testing.T) {
	withTempCache(t)
	// The list the user saw, with the mouse first.
	saveNumbering([]Device{
		{Address: "BB:11:22:33:44:55"},
		{Address: "AA:BB:CC:DD:EE:01"},
	})

	// By now the mouse disconnected, so Devices() puts it last and the old
	// index 1 would silently point at a different device.
	resorted := []Device{
		{Address: "AA:BB:CC:DD:EE:01", Alias: "Sony WH-1000XM4"},
		{Address: "BB:11:22:33:44:55", Alias: "Logitech Mouse"},
	}
	d, ok := deviceAtIndex(1, resorted)
	if !ok {
		t.Fatal("expected the remembered device to be found")
	}
	if d.Address != "BB:11:22:33:44:55" {
		t.Errorf("index 1 resolved to %q, want the mouse the user saw", d.Address)
	}
}

func TestNumberFallsBackWhenUnremembered(t *testing.T) {
	withTempCache(t)
	if _, ok := deviceAtIndex(1, sample()); ok {
		t.Error("nothing has been listed yet, so no remembered number should match")
	}
}

func TestNumberOutOfRange(t *testing.T) {
	withTempCache(t)
	saveNumbering(sample())
	if _, ok := deviceAtIndex(0, sample()); ok {
		t.Error("0 is not a valid number")
	}
	if _, ok := deviceAtIndex(9, sample()); ok {
		t.Error("9 is past the end of the remembered list")
	}
}

func TestNumberingSurvivesMissingCacheDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "does", "not", "exist"))
	saveNumbering(sample())
	if got := loadNumbering(); len(got) != 3 {
		t.Errorf("expected the cache dir to be created, loaded %d entries", len(got))
	}
	_ = os.RemoveAll(dir)
}
