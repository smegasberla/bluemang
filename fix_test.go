package main

import (
	"testing"
)

const cardsJSON = `[
  {
    "name": "bluez_card.A4_C1_39_41_ED_1A",
    "properties": {"api.bluez5.address": "A4:C1:39:41:ED:1A"},
    "profiles": {"a2dp-sink": {}, "headset-head-unit": {}, "off": {}}
  },
  {
    "name": "bluez_card.40_58_99_56_8C_E0",
    "properties": {"api.bluez5.address": "40:58:99:56:8C:E0"},
    "profiles": {"headset-head-unit": {}, "off": {}}
  },
  {
    "name": "alsa_card.pci-0000_00_1f.3",
    "properties": {},
    "profiles": {"output:analog-stereo": {}}
  }
]`

const sinksJSON = `[
  {
    "name": "bluez_output.A4_C1_39_41_ED_1A.1",
    "properties": {"api.bluez5.address": "A4:C1:39:41:ED:1A"}
  },
  {
    "name": "alsa_output.pci-0000_00_1f.3.analog-stereo",
    "properties": {}
  }
]`

func TestParseCards(t *testing.T) {
	cards, err := parseCards([]byte(cardsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 3 {
		t.Fatalf("got %d cards", len(cards))
	}
	if cards[0].Name != "bluez_card.A4_C1_39_41_ED_1A" {
		t.Errorf("first card is %q", cards[0].Name)
	}
}

func TestParseCardsRejectsGarbage(t *testing.T) {
	if _, err := parseCards([]byte("not json")); err == nil {
		t.Error("expected an error for broken JSON")
	}
}

func TestCardForAddress(t *testing.T) {
	cards, err := parseCards([]byte(cardsJSON))
	if err != nil {
		t.Fatal(err)
	}

	card, ok := cardForAddress(cards, "A4:C1:39:41:ED:1A")
	if !ok {
		t.Fatal("the earbuds card was not found")
	}
	if card.Name != "bluez_card.A4_C1_39_41_ED_1A" {
		t.Errorf("found %q", card.Name)
	}

	// The address comes from D-Bus as upper case, but a lower case query must work.
	if _, ok := cardForAddress(cards, "a4:c1:39:41:ed:1a"); !ok {
		t.Error("matching should ignore case")
	}

	if _, ok := cardForAddress(cards, "AA:BB:CC:DD:EE:FF"); ok {
		t.Error("an unknown address must not match the alsa card")
	}
}

func TestPickProfile(t *testing.T) {
	cards, err := parseCards([]byte(cardsJSON))
	if err != nil {
		t.Fatal(err)
	}
	// Prefer high quality playback when the device offers it.
	if got := pickProfile(cards[0]); got != "a2dp-sink" {
		t.Errorf("got %q, want a2dp-sink", got)
	}
	// Fall back to the headset profile, which still carries sound and the mic.
	if got := pickProfile(cards[1]); got != "headset-head-unit" {
		t.Errorf("got %q, want headset-head-unit", got)
	}
	// A card with neither is left alone rather than guessed at.
	if got := pickProfile(cards[2]); got != "" {
		t.Errorf("got %q, want no profile", got)
	}
}

func TestParseSinks(t *testing.T) {
	sinks, err := parseSinks([]byte(sinksJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(sinks) != 2 {
		t.Fatalf("got %d sinks", len(sinks))
	}
}

func TestSinkForAddress(t *testing.T) {
	sinks, err := parseSinks([]byte(sinksJSON))
	if err != nil {
		t.Fatal(err)
	}
	sink, ok := sinkForAddress(sinks, "A4:C1:39:41:ED:1A")
	if !ok {
		t.Fatal("the earbuds sink was not found")
	}
	if sink.Name != "bluez_output.A4_C1_39_41_ED_1A.1" {
		t.Errorf("found %q", sink.Name)
	}
	if _, ok := sinkForAddress(sinks, "AA:BB:CC:DD:EE:FF"); ok {
		t.Error("an unknown address must not match the alsa sink")
	}
}

func TestParseSinksRejectsGarbage(t *testing.T) {
	if _, err := parseSinks([]byte("[]garbage")); err == nil {
		t.Error("expected an error for broken JSON")
	}
}
