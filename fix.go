package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Headphones and earbuds (the soundcore P31i is a typical example) share one
// failure that bluez alone cannot fix: they connect, but the audio server keeps
// the card on the old profile, so you get no sound, sound only on one side, or
// calls that ignore the microphone. The card is already loaded from the last
// connection, so reconnecting is not enough: the profile has to be reset while
// the device is disconnected.

type pactlSink struct {
	Name       string            `json:"name"`
	Properties map[string]string `json:"properties"`
}

type pactlCard struct {
	Name          string            `json:"name"`
	Profiles      map[string]any    `json:"profiles"`
	Properties    map[string]string `json:"properties"`
	ActiveProfile string            `json:"active_profile"`
}

func (c pactlCard) address() string {
	return strings.ToUpper(c.Properties["api.bluez5.address"])
}

// parseCards reads the JSON that "pactl -f json list cards" prints.
func parseCards(data []byte) ([]pactlCard, error) {
	var cards []pactlCard
	if err := json.Unmarshal(data, &cards); err != nil {
		return nil, fmt.Errorf("cannot read the audio card list: %v", err)
	}
	return cards, nil
}

func cardForAddress(cards []pactlCard, address string) (pactlCard, bool) {
	want := normaliseMAC(address)
	for _, c := range cards {
		if normaliseMAC(c.address()) == want {
			return c, true
		}
	}
	return pactlCard{}, false
}

// pickProfile chooses the profile to switch to. High quality playback is the
// usual want, and the microphone profile is the fallback so a headset that only
// offers headset-head-unit still ends up usable.
func pickProfile(c pactlCard) string {
	for _, name := range []string{"a2dp-sink", "headset-head-unit"} {
		if _, ok := c.Profiles[name]; ok {
			return name
		}
	}
	return ""
}

// parseSinks reads the JSON that "pactl -f json list sinks" prints.
func parseSinks(data []byte) ([]pactlSink, error) {
	var sinks []pactlSink
	if err := json.Unmarshal(data, &sinks); err != nil {
		return nil, fmt.Errorf("cannot read the audio output list: %v", err)
	}
	return sinks, nil
}

// sinkForAddress finds the playback node of a connected bluetooth device.
// The card can be on the right profile and still not be where sound goes, which
// is the second half of the "connected but silent" problem.
func sinkForAddress(sinks []pactlSink, address string) (pactlSink, bool) {
	want := normaliseMAC(address)
	for _, s := range sinks {
		if normaliseMAC(strings.ToUpper(s.Properties["api.bluez5.address"])) == want {
			return s, true
		}
	}
	return pactlSink{}, false
}

// routeAudio makes the device the default output and takes it off mute. Both
// are no-ops when they are already correct.
func routeAudio(address string) (string, error) {
	out, err := runPactl("-f", "json", "list", "sinks")
	if err != nil {
		return "", err
	}
	sinks, err := parseSinks(out)
	if err != nil {
		return "", err
	}
	sink, ok := sinkForAddress(sinks, address)
	if !ok {
		return "", nil
	}
	if _, err := runPactl("set-default-sink", sink.Name); err != nil {
		return "", err
	}
	if _, err := runPactl("set-sink-mute", sink.Name, "0"); err != nil {
		return "", err
	}
	return sink.Name, nil
}

func runPactl(args ...string) ([]byte, error) {
	if _, err := exec.LookPath("pactl"); err != nil {
		return nil, errors.New("pactl is not installed, so the audio profile cannot be reset")
	}
	out, err := exec.Command("pactl", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("pactl %s failed", strings.Join(args, " "))
	}
	return out, nil
}

func loadCards() ([]pactlCard, error) {
	out, err := runPactl("-f", "json", "list", "cards")
	if err != nil {
		return nil, err
	}
	return parseCards(out)
}

// waitForCard gives the audio server a moment to build the card for a device
// that has just connected. PipeWire creates it a fraction of a second later than
// BlueZ reports the connection, and acting before it exists does nothing.
func waitForCard(address string, timeout time.Duration) (pactlCard, bool) {
	deadline := time.Now().Add(timeout)
	for {
		if cards, err := loadCards(); err == nil {
			if card, ok := cardForAddress(cards, address); ok {
				return card, true
			}
		}
		if time.Now().After(deadline) {
			return pactlCard{}, false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// waitForSink is the same idea for the playback node, which appears once the card
// has a profile that carries audio.
func waitForSink(address string, timeout time.Duration) (pactlSink, bool) {
	deadline := time.Now().Add(timeout)
	for {
		if out, err := runPactl("-f", "json", "list", "sinks"); err == nil {
			if sinks, err := parseSinks(out); err == nil {
				if sink, ok := sinkForAddress(sinks, address); ok {
					return sink, true
				}
			}
		}
		if time.Now().After(deadline) {
			return pactlSink{}, false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// repairAudioCard takes the card off its current profile and puts it back on the
// best one. It is called while the device is disconnected, which is the only
// moment the profile switch is guaranteed to take effect.
func repairAudioCard(address string) (string, error) {
	cards, err := loadCards()
	if err != nil {
		return "", err
	}
	card, ok := cardForAddress(cards, address)
	if !ok {
		return "", nil
	}
	profile := pickProfile(card)
	if profile == "" {
		return "", nil
	}
	if _, err := runPactl("set-card-profile", card.Name, "off"); err != nil {
		return "", err
	}
	if _, err := runPactl("set-card-profile", card.Name, profile); err != nil {
		return "", err
	}
	return profile, nil
}

// fixDevice disconnects, resets the audio profile and reconnects. It is shared
// by the CLI and the menu so both repair a device the same way.
func fixDevice(b *Bluez, d Device) error {
	ctx := context.Background()
	name := emph(d.DisplayName())

	fmt.Printf("Clearing %s...\n", name)
	if d.Connected {
		if err := b.Disconnect(ctx, d); err != nil {
			fmt.Printf("  %s\n", paint(yellow, "the disconnect failed, carrying on anyway: "+err.Error()))
		} else {
			fmt.Println("  disconnected")
		}
		time.Sleep(600 * time.Millisecond)
	} else {
		fmt.Println("  it was not connected")
	}

	profile, err := repairAudioCard(d.Address)
	switch {
	case err != nil:
		fmt.Printf("  %s\n", paint(yellow, "audio profile left alone: "+err.Error()))
	case profile == "":
		fmt.Printf("  %s\n", paint(dim, "no audio card yet, it appears once the device connects"))
	default:
		fmt.Printf("  audio profile reset to %s\n", paint(green, profile))
	}

	// A stale AVRCP or RFCOMM link can survive the disconnect, so the device is
	// asked to reconnect rather than trusted to be clean already.
	fmt.Printf("Connecting %s...", name)
	if err := b.Connect(ctx, d); err != nil {
		return err
	}
	if err := b.Refresh(); err != nil {
		return err
	}
	fixed, _ := b.Resolve(d.Address, b.Devices())

	// The card is built a moment after BlueZ reports the connection, so the
	// profile is asserted again now that it exists. WirePlumber autoswitches to
	// a headset profile whenever something opens the microphone, and that 8 kHz
	// mono profile is the one that sounds broken, so it is corrected here.
	if card, ok := waitForCard(d.Address, 6*time.Second); ok {
		want := pickProfile(card)
		if want != "" && card.ActiveProfile != want {
			if profile, err := repairAudioCard(d.Address); err == nil && profile != "" {
				fmt.Printf("\n%s\n", paint(dim, "the audio server had it on "+card.ActiveProfile+", switched it to "+profile))
			}
		}
	} else {
		fmt.Printf("\n%s\n", paint(yellow, "the audio server never built a card for it. "+
			"Check 'bluetoothctl info "+d.Address+"' and try again."))
	}

	// The card only exists once the device is back, so routing happens last.
	if _, ok := waitForSink(d.Address, 6*time.Second); ok {
		if sink, err := routeAudio(d.Address); err != nil {
			fmt.Printf("\n%s\n", paint(yellow, "could not make it the default output: "+err.Error()))
		} else if sink != "" {
			fmt.Printf("\nSound now goes to %s.\n", emph(sink))
		}
	} else {
		fmt.Printf("\n%s\n", paint(yellow, "it has no audio output yet, so nothing to route"))
	}

	fmt.Printf("\n%s\n", paint(green, "Fixed."))
	if fixed.Connected {
		fmt.Printf("%s is connected again.\n", emph(fixed.DisplayName()))
	} else {
		fmt.Printf("%s did not come back yet. If it stays away, put it in pairing mode and run 'bluemang pair %s'.\n",
			emph(fixed.DisplayName()), fixed.Address)
	}
	return nil
}

func runFix(args []string) error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	positional := withoutFlags(args)
	if len(positional) == 0 {
		return errors.New("which device do you want to fix? add a number from the list, a name, or a MAC address")
	}
	d, err := b.Resolve(positional[0], b.Devices())
	if err != nil {
		// Falling back to the remembered list is the whole point: the earbuds
		// are usually out of range and BlueZ has already dropped them.
		k, ok := knownForResolve(positional[0])
		if !ok {
			return err
		}
		d = k
	}
	if !d.Paired && !d.Bonded {
		return fmt.Errorf("%s is not paired yet, run 'bluemang pair %s' first", emph(d.DisplayName()), d.Address)
	}
	// A remembered device has no D-Bus path, so it has to be found again before
	// anything can be connected to it.
	present, err := ensurePresent(b, d)
	if err != nil {
		return err
	}
	return fixDevice(b, present)
}
