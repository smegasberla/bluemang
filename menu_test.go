package main

import (
	"testing"
)

// The menu builds itself from live state, so these tests cover the shape of the
// list rather than the key handling: which action a device gets, and which
// entries require a second keypress.

func menuItemsForDevicesTest(devices []Device) []menuItem {
	return deviceMenuItems(nil, devices)
}

func TestForgetNeedsConfirmation(t *testing.T) {
	items := menuItemsForDevicesTest([]Device{
		{Address: "AA:BB:CC:DD:EE:01", Alias: "Paired Headset", Paired: true},
		{Address: "AA:BB:CC:DD:EE:02", Alias: "Live Mouse", Connected: true},
		{Address: "AA:BB:CC:DD:EE:03", Alias: "New Speaker"},
	})

	got := map[string]menuItem{}
	for _, it := range items {
		got[it.label] = it
	}

	if _, ok := got["Connect Paired Headset"]; !ok {
		t.Error("a paired device should offer Connect")
	}
	if _, ok := got["Disconnect Live Mouse"]; !ok {
		t.Error("a connected device should offer Disconnect")
	}
	if _, ok := got["Pair New Speaker"]; !ok {
		t.Error("a device in range should offer Pair")
	}

	forget, ok := got["Forget Paired Headset"]
	if !ok {
		t.Fatal("a paired device should offer Forget")
	}
	if !forget.confirm {
		t.Error("Forget must ask for confirmation, otherwise a stray enter unpairs it")
	}

	for _, it := range items {
		if it.label == "Forget Paired Headset" {
			continue
		}
		if it.confirm {
			t.Errorf("%q should not need confirmation", it.label)
		}
	}
}

func TestConnectedDeviceIsNotOfferedPair(t *testing.T) {
	items := menuItemsForDevicesTest([]Device{
		{Address: "AA:BB:CC:DD:EE:01", Alias: "Live Mouse", Connected: true},
	})
	for _, it := range items {
		if it.label == "Pair Live Mouse" {
			t.Error("an already connected device should not be offered pairing")
		}
	}
}

func TestMenuHasGlobalActions(t *testing.T) {
	items := globalMenuItems(nil, Adapter{})
	labels := map[string]bool{}
	for _, it := range items {
		labels[it.label] = true
	}
	for _, want := range []string{
		"Scan for devices",
		"Turn bluetooth on or off",
		"Make this computer discoverable",
		"Quit",
	} {
		if !labels[want] {
			t.Errorf("missing menu entry %q", want)
		}
	}
}

func TestQuitHasNoAction(t *testing.T) {
	items := globalMenuItems(nil, Adapter{})
	for _, it := range items {
		if it.label == "Quit" && it.action != nil {
			t.Error("Quit should be handled by the loop, not by an action")
		}
	}
}

func TestPairedDeviceOffersFix(t *testing.T) {
	items := menuItemsForDevicesTest([]Device{
		{Address: "AA:BB:CC:DD:EE:01", Alias: "Earbuds", Paired: true},
		{Address: "AA:BB:CC:DD:EE:03", Alias: "New Speaker"},
	})
	found := false
	for _, it := range items {
		if it.label == "Fix Earbuds" {
			found = true
			if it.action == nil {
				t.Error("Fix should do something")
			}
			if it.confirm {
				t.Error("Fix should not need confirmation, it changes no pairing")
			}
		}
		if it.label == "Fix New Speaker" {
			t.Error("an unpaired device has no audio card to fix")
		}
	}
	if !found {
		t.Error("paired devices should offer Fix")
	}
}
