package main

import (
	"context"
	"fmt"
	"time"
)

// The remembered list, as a command. BlueZ drops an unpaired device the moment it
// stops advertising, so without this a name you scanned ten minutes ago is gone.

func formatLastSeen(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

func runKnown(args []string) error {
	positional := withoutFlags(args)
	clear := hasFlag(args, "--clear")

	if clear {
		if err := clearKnown(); err != nil {
			return err
		}
		fmt.Println("Forgotten every remembered device. 'bluemang scan' will start the list again.")
		return nil
	}

	if len(positional) > 0 && (positional[0] == "rm" || positional[0] == "remove") {
		if len(positional) < 2 {
			return fmt.Errorf("which remembered device? add a number from 'bluemang known', a name, or a MAC address")
		}
		return forgetKnownCommand(positional[1])
	}

	devices := knownDevices()
	if len(devices) == 0 {
		fmt.Println("No devices remembered yet.")
		fmt.Println(paint(dim, "Run 'bluemang scan' to look for devices in range."))
		return nil
	}

	// This is the list people navigate by, so its numbers have to be the numbers
	// every other command resolves. Saving them here makes "fix 1" mean the row
	// that was printed as 1.
	saveNumbering(devices)
	lastSeen := make(map[string]time.Time, len(devices))
	for _, k := range loadStore() {
		lastSeen[normaliseMAC(k.Address)] = k.LastSeen
	}

	fmt.Printf("%s\n\n", paint(bold, "Remembered devices"))
	for i, d := range devices {
		state := paint(gray, "unpaired")
		if d.Paired || d.Bonded {
			state = paint(blue, "paired")
		}
		fmt.Printf("  %s %-34s %s  %-14s %s\n",
			paint(dim, fmt.Sprintf("%2d", i+1)),
			clip(d.DisplayName(), 34),
			paint(gray, d.Address),
			state,
			paint(dim, "seen "+formatLastSeen(lastSeen[normaliseMAC(d.Address)])),
		)
	}
	fmt.Println()
	fmt.Println(paint(dim, "  bluemang fix 1            fix one of these by number"))
	fmt.Println(paint(dim, "  bluemang known rm 1       drop it from this list"))
	fmt.Println(paint(dim, "  bluemang known --clear    drop all of them"))
	return nil
}

func forgetKnownCommand(query string) error {
	var target KnownDevice
	found := false
	if n, err := parseIndex(query); err == nil {
		// Same order as the printed list, so the number always matches the row.
		list := knownDevices()
		if n >= 1 && n <= len(list) {
			d := list[n-1]
			target, found = KnownDevice{Address: d.Address, Name: d.DisplayName(), Paired: d.Paired}, true
		}
	} else if k, ok := findKnown(query); ok {
		target, found = k, true
	}
	if !found {
		return fmt.Errorf("no remembered device matches %q, run 'bluemang known' to see them", query)
	}
	if err := forgetKnown(target.Address); err != nil {
		return err
	}
	fmt.Printf("%s removed from the remembered list.\n", emph(target.Name))
	return nil
}

// ensurePresent returns a Device BlueZ can actually talk to. A remembered device
// whose object is gone has to come back into range first, which is what makes
// "bluemang fix 1" work without a manual scan beforehand.
func ensurePresent(b *Bluez, d Device) (Device, error) {
	if d.Path != "" {
		return d, nil
	}
	seconds := 8
	fmt.Printf("%s is not in range right now, looking for it for %ds...\n", emph(d.DisplayName()), seconds)
	if err := b.Scan(context.Background(), time.Duration(seconds)*time.Second); err != nil {
		return d, err
	}
	if err := b.Refresh(); err != nil {
		return d, err
	}
	if live, err := b.Resolve(d.Address, b.Devices()); err == nil && live.Path != "" {
		_ = remember(b.Devices())
		return live, nil
	}
	return d, fmt.Errorf("%s did not show up. Turn it on and take it out of the case, or run 'bluemang pair %s' if it was never paired",
		emph(d.DisplayName()), d.Address)
}

// requirePresent rejects a remembered device for commands that act on a live
// D-Bus object, with a message that says what to do instead.
func requirePresent(d Device) error {
	if d.Path != "" {
		return nil
	}
	return fmt.Errorf("%s is not in range, so it has to be found again first. "+
		"Run 'bluemang scan' or 'bluemang fix %s', which looks for it on its own", emph(d.DisplayName()), d.Address)
}
