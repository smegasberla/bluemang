package main

import (
	"strings"
	"testing"
	"time"
)

func TestRequirePresentRejectsRemembered(t *testing.T) {
	// A remembered device has no D-Bus path, and trust/block/rename cannot act
	// on it. The message has to say what to run instead.
	err := requirePresent(Device{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"})
	if err == nil {
		t.Fatal("expected an error for a device with no D-Bus path")
	}
	if !strings.Contains(err.Error(), "soundcore P31i") {
		t.Errorf("message should name the device: %v", err)
	}
	if !strings.Contains(err.Error(), "bluemang fix A4:C1:39:41:ED:1A") {
		t.Errorf("message should say how to find it: %v", err)
	}
}

func TestRequirePresentAcceptsLive(t *testing.T) {
	if err := requirePresent(Device{Path: "/org/bluez/hci0/dev_A4_C1_39_41_ED_1A"}); err != nil {
		t.Errorf("a live device should pass: %v", err)
	}
}

func TestForgetKnownCommandByNumber(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{
		{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i", Paired: true},
		{Address: "64:E7:D8:44:19:A3", Alias: "[TV] Samsung"},
	})
	before := knownDevices()
	if len(before) != 2 {
		t.Fatalf("got %d remembered devices", len(before))
	}
	target := before[1]

	if err := forgetKnownCommand("2"); err != nil {
		t.Fatal(err)
	}
	if _, ok := findKnown(target.Address); ok {
		t.Errorf("row 2 (%s) should be gone", target.Address)
	}
	if _, ok := findKnown(before[0].Address); !ok {
		t.Error("row 1 should still be remembered")
	}
}

func TestForgetKnownCommandRejectsUnknownNumber(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "soundcore P31i"}})
	if err := forgetKnownCommand("7"); err == nil {
		t.Error("expected an error for a number that is not in the list")
	}
	if err := forgetKnownCommand("nintendo"); err == nil {
		t.Error("expected an error for a name that is not remembered")
	}
}

func TestKnownListOrderIsStableForNumbers(t *testing.T) {
	withTempState(t)
	_ = remember([]Device{{Address: "FA:25:51:4B:7F:4A", Alias: "aaa first alphabetically"}})
	time.Sleep(10 * time.Millisecond)
	_ = remember([]Device{{Address: "A4:C1:39:41:ED:1A", Alias: "zzz last alphabetically", Paired: true}})

	list := knownDevices()
	if len(list) != 2 {
		t.Fatalf("got %d devices", len(list))
	}
	// Paired devices come first, ahead of the alphabet.
	if list[0].Address != "A4:C1:39:41:ED:1A" {
		t.Errorf("first row is %q, want the paired device", list[0].Address)
	}
}
