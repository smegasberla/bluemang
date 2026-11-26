package main

import (
	"os"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

// withStdin replaces os.Stdin for the duration of fn.
func withStdin(t *testing.T, input string, fn func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(input); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	old := os.Stdin
	os.Stdin = r
	defer func() {
		os.Stdin = old
		_ = r.Close()
	}()
	fn()
}

func sample() []Device {
	return []Device{
		{Path: "/org/bluez/hci0/dev_AA", Address: "AA:BB:CC:DD:EE:01", Alias: "Sony WH-1000XM4", Paired: true},
		{Path: "/org/bluez/hci0/dev_AA2", Address: "AA:BB:CC:DD:EE:02", Alias: "Sony Speaker", Paired: false},
		{Path: "/org/bluez/hci0/dev_BB", Address: "BB:11:22:33:44:55", Alias: "Logitech Mouse", Connected: true},
	}
}

func TestNormaliseMAC(t *testing.T) {
	cases := map[string]string{
		"aa:bb:cc:dd:ee:ff": "AA:BB:CC:DD:EE:FF",
		"AA-BB-CC-DD-EE-FF": "AA:BB:CC:DD:EE:FF",
		"aabbccddeeff":      "AABBCCDDEEFF",
		"  aa:bb  ":         "AA:BB",
	}
	for in, want := range cases {
		if got := normaliseMAC(in); got != want {
			t.Errorf("normaliseMAC(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveByIndex(t *testing.T) {
	withTempCache(t)
	b := &Bluez{}
	pool := sample()
	d, err := b.Resolve("1", pool)
	if err != nil {
		t.Fatal(err)
	}
	if d.Alias != "Sony WH-1000XM4" {
		t.Errorf("got %q", d.Alias)
	}
	if _, err := b.Resolve("9", pool); err == nil {
		t.Error("expected an error for an out of range index")
	}
	if _, err := b.Resolve("0", pool); err == nil {
		t.Error("expected an error for index 0")
	}
}

func TestResolveByMAC(t *testing.T) {
	withTempCache(t)
	b := &Bluez{}
	pool := sample()

	d, err := b.Resolve("bb:11:22:33:44:55", pool)
	if err != nil {
		t.Fatal(err)
	}
	if d.Alias != "Logitech Mouse" {
		t.Errorf("full MAC gave %q", d.Alias)
	}

	d, err = b.Resolve("BB-11-22", pool)
	if err != nil {
		t.Fatal(err)
	}
	if d.Address != "BB:11:22:33:44:55" {
		t.Errorf("MAC prefix gave %q", d.Address)
	}
}

func TestResolveByName(t *testing.T) {
	withTempCache(t)
	b := &Bluez{}
	pool := sample()

	d, err := b.Resolve("logitech mouse", pool)
	if err != nil {
		t.Fatal(err)
	}
	if d.Address != "BB:11:22:33:44:55" {
		t.Errorf("exact name gave %q", d.Address)
	}

	d, err = b.Resolve("wh-1000", pool)
	if err != nil {
		t.Fatal(err)
	}
	if d.Address != "AA:BB:CC:DD:EE:01" {
		t.Errorf("partial name gave %q", d.Address)
	}
}

func TestResolveAmbiguous(t *testing.T) {
	withTempCache(t)
	b := &Bluez{}
	_, err := b.Resolve("sony", sample())
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
	if !strings.Contains(err.Error(), "more than one device") {
		t.Errorf("unhelpful message: %v", err)
	}
	if !strings.Contains(err.Error(), "BB:11") && !strings.Contains(err.Error(), "AA:BB:CC:DD:EE:01") {
		t.Errorf("ambiguity error should list candidates: %v", err)
	}
}

func TestResolveMissing(t *testing.T) {
	withTempCache(t)
	b := &Bluez{}
	if _, err := b.Resolve("nintendo", sample()); err == nil {
		t.Fatal("expected not found error")
	}
	if _, err := b.Resolve("", sample()); err == nil {
		t.Fatal("expected an error for an empty query")
	}
}

func TestDeviceKind(t *testing.T) {
	cases := map[string]string{
		"audio-headset":     "headphones",
		"audio-headphones":  "headphones",
		"audio-speakers":    "speaker",
		"phone":             "phone",
		"input-mouse":       "mouse",
		"input-keyboard":    "keyboard",
		"input-gaming":      "gamepad",
		"computer":          "computer",
		"":                  "device",
		"something-strange": "something-strange",
	}
	for icon, want := range cases {
		d := Device{Icon: icon}
		if got := d.Kind(); got != want {
			t.Errorf("Kind(%q) = %q, want %q", icon, got, want)
		}
	}
}

func TestDisplayNameFallsBackToAddress(t *testing.T) {
	d := Device{Address: "AA:BB:CC:DD:EE:FF"}
	if got := d.DisplayName(); got != "AA:BB:CC:DD:EE:FF" {
		t.Errorf("got %q", got)
	}
	d.Alias = "Speaker"
	if got := d.DisplayName(); got != "Speaker" {
		t.Errorf("alias should win, got %q", got)
	}
}

func TestStatusCell(t *testing.T) {
	cases := []struct {
		device Device
		want   string
	}{
		{Device{Connected: true}, "connected"},
		{Device{Paired: true}, "paired"},
		{Device{Blocked: true, Paired: true}, "blocked"},
		{Device{}, "unpaired"},
		{Device{Paired: true, Trusted: true}, "paired, trusted"},
		{Device{Paired: true, HasBattery: true, Battery: 80}, "paired, 80% battery"},
	}
	for _, c := range cases {
		if got := statusCell(c.device).plain; got != c.want {
			t.Errorf("statusCell(%+v) = %q, want %q", c.device, got, c.want)
		}
	}
}

func TestSignalLabel(t *testing.T) {
	cases := map[int]string{-40: "strong", -60: "good", -80: "weak", -95: "far"}
	for rssi, want := range cases {
		if got := signalLabel(rssi); got != want {
			t.Errorf("signalLabel(%d) = %q, want %q", rssi, got, want)
		}
	}
}

func TestRenderTableAlignsColumns(t *testing.T) {
	colorEnabled = false
	defer func() { colorEnabled = false }()

	out := renderTable(
		[]string{"", "name", "status"},
		[][]cell{
			{plainCell("1"), plainCell("Short"), plainCell("connected")},
			{plainCell("2"), plainCell("A much longer name"), plainCell("paired")},
		},
	)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %q", len(lines), out)
	}
	for _, line := range lines {
		if strings.HasSuffix(line, " ") {
			t.Errorf("line has trailing spaces: %q", line)
		}
	}
	if !strings.Contains(lines[1], "Short      ") {
		t.Errorf("first column not padded to the widest row: %q", lines[1])
	}
}

func TestClip(t *testing.T) {
	if got := clip("abcdef", 4); got != "abc…" {
		t.Errorf("got %q", got)
	}
	if got := clip("ab", 4); got != "ab" {
		t.Errorf("got %q", got)
	}
}

func TestParseOnOff(t *testing.T) {
	for _, on := range []string{"on", "ON", "yes", "true", "1", "enable"} {
		got, err := parseOnOff([]string{on}, "usage")
		if err != nil || !got {
			t.Errorf("%q should mean on (got %v, %v)", on, got, err)
		}
	}
	for _, off := range []string{"off", "OFF", "no", "false", "0", "disable"} {
		got, err := parseOnOff([]string{off}, "usage")
		if err != nil || got {
			t.Errorf("%q should mean off (got %v, %v)", off, got, err)
		}
	}
	if _, err := parseOnOff([]string{"maybe"}, "usage"); err == nil {
		t.Error("expected an error for an unknown word")
	}
	if _, err := parseOnOff(nil, "usage"); err == nil {
		t.Error("expected an error when no value is given")
	}
}

func TestHasFlag(t *testing.T) {
	if !hasFlag([]string{"--all"}, "--all", "-a") {
		t.Error("expected --all to be found")
	}
	if !hasFlag([]string{"-a"}, "--all", "-a") {
		t.Error("expected -a to be found")
	}
	if hasFlag(nil, "--all") {
		t.Error("expected no flag")
	}
}

func TestParseIndex(t *testing.T) {
	for in, want := range map[string]int{"1": 1, "#3": 3, " 12 ": 12} {
		got, err := parseIndex(in)
		if err != nil || got != want {
			t.Errorf("parseIndex(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	if _, err := parseIndex("abc"); err == nil {
		t.Error("expected an error for a non number")
	}
}

func TestVariantHelpers(t *testing.T) {
	props := map[string]dbus.Variant{
		"Alias":   dbus.MakeVariant("Speaker"),
		"Paired":  dbus.MakeVariant(true),
		"Wrong":   dbus.MakeVariant(42),
		"Missing": dbus.MakeVariant(""),
	}
	if got := vStr(props, "Alias"); got != "Speaker" {
		t.Errorf("got %q", got)
	}
	if got := vStr(props, "Wrong"); got != "" {
		t.Errorf("wrong type should give an empty string, got %q", got)
	}
	if got := vStr(props, "Nope"); got != "" {
		t.Errorf("missing key should give an empty string, got %q", got)
	}
	if !vBool(props, "Paired") {
		t.Error("expected paired to be true")
	}
	if vBool(props, "Wrong") {
		t.Error("wrong type should give false")
	}
}

func TestConfirmOrCancel(t *testing.T) {
	cases := map[string]error{
		"y\n":     nil,
		"yes\n":   nil,
		"Y\n":     nil,
		" YES \n": nil,
		"n\n":     errCancelled,
		"\n":      errCancelled,
		"nope\n":  errCancelled,
		"":        errCancelled,
	}
	for input, want := range cases {
		withStdin(t, input, func() {
			got := confirmOrCancel("Forget it?")
			if want == nil && got != nil {
				t.Errorf("input %q cancelled, want accepted", input)
			}
			if want != nil && got == nil {
				t.Errorf("input %q was accepted, want cancelled", input)
			}
		})
	}
}

func TestWithoutFlags(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{[]string{"-y", "2"}, []string{"2"}},
		{[]string{"2", "-y"}, []string{"2"}},
		{[]string{"--yes", "headphones"}, []string{"headphones"}},
		{[]string{"headphones"}, []string{"headphones"}},
		{[]string{"-"}, []string{"-"}},
		{nil, []string{}},
	}
	for _, c := range cases {
		got := withoutFlags(c.in)
		if len(got) != len(c.want) {
			t.Errorf("withoutFlags(%v) = %v, want %v", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("withoutFlags(%v) = %v, want %v", c.in, got, c.want)
				break
			}
		}
	}
}

func TestForgetFlagAnywhere(t *testing.T) {
	withTempCache(t)
	saveNumbering([]Device{{Address: "BB:11:22:33:44:55"}})
	b := &Bluez{}
	for _, args := range [][]string{{"-y", "1"}, {"1", "-y"}, {"--yes", "1"}} {
		if got := withoutFlags(args); len(got) != 1 || got[0] != "1" {
			t.Fatalf("withoutFlags(%v) = %v", args, got)
		}
		if d, err := b.Resolve("1", []Device{{Address: "BB:11:22:33:44:55"}}); err != nil || d.Address == "" {
			t.Fatalf("number should still resolve with %v: %v", args, err)
		}
	}
}
