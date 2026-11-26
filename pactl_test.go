package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeStubPactl puts a fake pactl first on PATH that records its arguments and
// answers "list cards" and "list sinks" with the fixtures above.
func writeStubPactl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")

	script := `#!/bin/sh
printf '%s\n' "$*" >> "` + log + `"
case "$*" in
  "-f json list cards") cat "` + filepath.Join(dir, "cards.json") + `" ;;
  "-f json list sinks") cat "` + filepath.Join(dir, "sinks.json") + `" ;;
esac
exit 0
`
	for name, body := range map[string]string{
		"pactl":      script,
		"cards.json": cardsJSON,
		"sinks.json": sinksJSON,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func readCalls(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestRepairAudioCardSwitchesOffThenOn(t *testing.T) {
	log := writeStubPactl(t)

	profile, err := repairAudioCard("A4:C1:39:41:ED:1A")
	if err != nil {
		t.Fatal(err)
	}
	if profile != "a2dp-sink" {
		t.Errorf("profile is %q", profile)
	}

	calls := readCalls(t, log)
	var sets []string
	for _, c := range calls {
		if strings.HasPrefix(c, "set-card-profile") {
			sets = append(sets, c)
		}
	}
	if len(sets) != 2 {
		t.Fatalf("expected two profile changes, got %v", sets)
	}
	// Off first, otherwise the switch back to a2dp is a no-op and the stale
	// profile survives the reconnect.
	if !strings.HasSuffix(sets[0], " off") {
		t.Errorf("first call should turn the card off, got %q", sets[0])
	}
	if !strings.HasSuffix(sets[1], " a2dp-sink") {
		t.Errorf("second call should select a2dp-sink, got %q", sets[1])
	}
	if !strings.Contains(sets[0], "bluez_card.A4_C1_39_41_ED_1A") {
		t.Errorf("wrong card targeted: %q", sets[0])
	}
}

func TestRepairAudioCardSkipsUnknownDevice(t *testing.T) {
	log := writeStubPactl(t)

	profile, err := repairAudioCard("AA:BB:CC:DD:EE:FF")
	if err != nil {
		t.Fatal(err)
	}
	if profile != "" {
		t.Errorf("expected no profile change, got %q", profile)
	}
	for _, c := range readCalls(t, log) {
		if strings.HasPrefix(c, "set-card-profile") {
			t.Errorf("no card should have been touched: %q", c)
		}
	}
}

func TestRouteAudioSetsDefaultAndUnmutes(t *testing.T) {
	log := writeStubPactl(t)

	sink, err := routeAudio("A4:C1:39:41:ED:1A")
	if err != nil {
		t.Fatal(err)
	}
	if sink != "bluez_output.A4_C1_39_41_ED_1A.1" {
		t.Errorf("sink is %q", sink)
	}

	calls := readCalls(t, log)
	joined := strings.Join(calls, "\n")
	if !strings.Contains(joined, "set-default-sink bluez_output.A4_C1_39_41_ED_1A.1") {
		t.Errorf("the device was not made the default output: %v", calls)
	}
	if !strings.Contains(joined, "set-sink-mute bluez_output.A4_C1_39_41_ED_1A.1 0") {
		t.Errorf("the device was not unmuted: %v", calls)
	}
}

func TestRouteAudioSkipsUnknownDevice(t *testing.T) {
	log := writeStubPactl(t)

	if sink, err := routeAudio("AA:BB:CC:DD:EE:FF"); err != nil || sink != "" {
		t.Fatalf("sink=%q err=%v", sink, err)
	}
	for _, c := range readCalls(t, log) {
		if strings.HasPrefix(c, "set-default-sink") {
			t.Errorf("no sink should have been touched: %q", c)
		}
	}
}

func TestPactlMissingIsReported(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := loadCards()
	if err == nil {
		t.Fatal("expected an error when pactl is not installed")
	}
	if !strings.Contains(err.Error(), "pactl") {
		t.Errorf("unhelpful message: %v", err)
	}
}
