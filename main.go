package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const version = "1.4.0"

func main() {
	if len(os.Args) < 2 {
		if err := runStatus(); err != nil {
			fail(err)
		}
		return
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	err := dispatch(cmd, args)
	if errors.Is(err, errCancelled) {
		fmt.Println("Cancelled.")
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, paint(red, "error:")+" "+err.Error())
		os.Exit(1)
	}
}

func dispatch(cmd string, args []string) error {
	switch cmd {
	case "help", "-h", "--help", "-help":
		printHelp()
		return nil
	case "version", "--version", "-v":
		fmt.Printf("bluemang %s\n", version)
		return nil
	case "status", "st":
		return runStatus()
	case "list", "ls", "devices":
		return runList(args)
	case "scan", "discover", "find":
		return runScan(args)
	case "connect", "on":
		return runConnect(args)
	case "disconnect", "off":
		return runDisconnect(args)
	case "pair", "add":
		return runPair(args)
	case "forget", "unpair", "remove", "rm":
		return runForget(args)
	case "trust", "untrust":
		return runTrust(args, cmd == "trust")
	case "block", "unblock":
		return runBlock(args, cmd == "block")
	case "rename":
		return runRename(args)
	case "info", "show":
		return runInfo(args)
	case "fix", "repair", "reset":
		return runFix(args)
	case "known", "remembered", "saved":
		return runKnown(args)
	case "power":
		return runPower(args)
	case "discoverable", "pairing":
		return runDiscoverable(args)
	case "menu", "tui", "ui":
		return runMenu()
	// aliases people type out of habit
	case "bt", "bluetooth":
		return runStatus()
	}
	return fmt.Errorf("unknown command %q, run 'bluemang help' to see what is available", cmd)
}

func printHelp() {
	fmt.Printf("%s %s\n", paint(bold, "bluemang"), paint(dim, version))
	fmt.Println("A friendly command line for bluetooth.")
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Daily use"))
	fmt.Println("  bluemang                        show controller and paired devices")
	fmt.Println("  bluemang list                   list paired devices, numbered")
	fmt.Println("  bluemang list --all             list every known device")
	fmt.Println("  bluemang scan                   find devices in range (15s)")
	fmt.Println("  bluemang scan 30                scan for 30 seconds")
	fmt.Println("  bluemang info <device>          everything about one device")
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Connect"))
	fmt.Println("  bluemang connect <device>       connect (by number, name or MAC)")
	fmt.Println("  bluemang disconnect <device>    disconnect")
	fmt.Println("  bluemang pair <device>          pair and connect a new device")
	fmt.Println("  bluemang forget <device>        forget it, it will need pairing again")
	fmt.Println("  bluemang forget <device> -y     same, without the confirmation")
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "When sound stops working"))
	fmt.Println("  bluemang fix <device>           re-pair the audio side and reconnect")
	fmt.Println(paint(dim, "                                  the one to try when earbuds connect but play nothing"))
	fmt.Println(paint(dim, "                                  works on remembered devices, no rescan needed"))
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Remembered devices"))
	fmt.Println("  bluemang known                  everything ever seen, with when it was last seen")
	fmt.Println("  bluemang known rm <device>      drop one from that list")
	fmt.Println("  bluemang known --clear          drop all of them")
	fmt.Println(paint(dim, "                                  scans and lists fill this in automatically"))
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Manage"))
	fmt.Println("  bluemang trust <device>         auto reconnect without asking")
	fmt.Println("  bluemang untrust <device>       stop auto reconnecting")
	fmt.Println("  bluemang block <device>         block it entirely")
	fmt.Println("  bluemang unblock <device>       remove the block")
	fmt.Println("  bluemang rename <device> <name> give it a nickname")
	fmt.Println("  bluemang power on|off           turn the bluetooth radio on or off")
	fmt.Println("  bluemang discoverable on|off    let other devices find this computer")
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Interactive"))
	fmt.Println("  bluemang menu                   arrow keys, no arguments to memorise")
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Picking a device"))
	fmt.Println("  Anywhere a <device> is asked for you can use:")
	fmt.Println(paint(dim, "    a number from the last list    bluemang connect 2"))
	fmt.Println(paint(dim, "    part of the name               bluemang connect headphones"))
	fmt.Println(paint(dim, "    a MAC or part of it            bluemang connect A4:C1"))
	fmt.Println(paint(dim, "    a remembered device            bluemang fix soundcore (no rescan needed)"))
	fmt.Println()
	fmt.Printf("%s\n", paint(bold, "Short names"))
	fmt.Println(paint(dim, "  ls=list  rm=forget  on=connect  off=disconnect  ui=menu  known=saved"))
}

func mustBlueZ() (*Bluez, error) {
	b, err := OpenBluez()
	if err != nil {
		return nil, err
	}
	return b, nil
}

func runStatus() error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	adapters := b.Adapters()
	if len(adapters) == 0 {
		return errors.New("no bluetooth adapter found, check 'rfkill list' and make sure the bluetooth service is running")
	}
	printAdapter(adapters[0])

	paired := b.PairedDevices()
	fmt.Println()
	if len(paired) == 0 {
		fmt.Println(paint(dim, "  No paired devices yet. Run 'bluemang scan' to look for some."))
		printHints()
		return nil
	}
	printDevices(paired, true)
	printHints()
	return nil
}

func runList(args []string) error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	showAll := hasFlag(args, "--all", "-a", "all")
	live := b.Devices()
	_ = remember(live)
	devices := live
	if !showAll {
		devices = b.PairedDevices()
	}
	if len(devices) == 0 {
		if showAll {
			fmt.Println("No devices known yet.")
		} else {
			fmt.Println("No paired devices yet.")
		}
		fmt.Println(paint(dim, "Run 'bluemang scan' to search for devices in range."))
		return nil
	}
	printDevices(devices, true)
	if !showAll {
		fmt.Println(paint(dim, "\n  --all  also show unpaired devices"))
	}
	return nil
}

func runScan(args []string) error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	seconds := 15
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
			seconds = n
		}
	}
	if seconds > 120 {
		seconds = 120
	}
	if isTerminal(os.Stdout) {
		if err := spinner(seconds, func() error {
			return b.Scan(context.Background(), time.Duration(seconds)*time.Second)
		}); err != nil {
			return err
		}
	} else {
		fmt.Printf("Scanning for %ds...\n", seconds)
		if err := b.Scan(context.Background(), time.Duration(seconds)*time.Second); err != nil {
			return err
		}
	}
	if err := b.Refresh(); err != nil {
		return err
	}
	devices := b.Devices()
	// Everything seen once is remembered, so "fix" and "list" still work after
	// BlueZ has dropped the device again.
	_ = remember(devices)
	if len(devices) == 0 {
		fmt.Println("Nothing found. Make sure the device is switched on and in pairing mode.")
		return nil
	}
	fmt.Println()
	printDevices(devices, true)
	fmt.Println(paint(dim, "\n  bluemang pair <number>   to pair and connect"))
	return nil
}

func runConnect(args []string) error {
	return withDevice(args, "connect", func(b *Bluez, d Device) error {
		if d.Connected {
			fmt.Printf("%s is already connected.\n", emph(d.DisplayName()))
			return nil
		}
		if !d.Paired && !d.Bonded {
			return fmt.Errorf("%s is not paired yet, use 'bluemang pair %s'", emph(d.DisplayName()), d.Address)
		}
		// A device remembered from an earlier scan has no D-Bus object yet.
		present, err := ensurePresent(b, d)
		if err != nil {
			return err
		}
		d = present
		fmt.Printf("Connecting to %s...", emph(d.DisplayName()))
		if err := b.Connect(context.Background(), d); err != nil {
			return err
		}
		fmt.Printf("\n%s\n", paint(green, "Connected."))
		return nil
	})
}

func runDisconnect(args []string) error {
	return withDevice(args, "disconnect", func(b *Bluez, d Device) error {
		if !d.Connected {
			fmt.Printf("%s is not connected.\n", emph(d.DisplayName()))
			return nil
		}
		fmt.Printf("Disconnecting from %s...", emph(d.DisplayName()))
		if err := b.Disconnect(context.Background(), d); err != nil {
			return err
		}
		fmt.Printf("\n%s\n", paint(green, "Disconnected."))
		return nil
	})
}

func runPair(args []string) error {
	return withDevice(args, "pair", func(b *Bluez, d Device) error {
		if d.Paired || d.Bonded {
			fmt.Printf("%s is already paired.\n", emph(d.DisplayName()))
		} else {
			fmt.Printf("Pairing with %s...", emph(d.DisplayName()))
			if err := b.Pair(context.Background(), d); err != nil {
				return err
			}
			fmt.Printf("\n%s\n", paint(green, "Paired."))
		}
		if err := b.Refresh(); err != nil {
			return err
		}
		d = b.Find(d.Path)
		if d.Connected {
			fmt.Printf("%s is connected.\n", emph(d.DisplayName()))
			return nil
		}
		fmt.Printf("Connecting to %s...", emph(d.DisplayName()))
		if err := b.Connect(context.Background(), d); err != nil {
			return err
		}
		fmt.Printf("\n%s\n", paint(green, "Connected."))
		return nil
	})
}

// errCancelled reports that the user said no at a confirmation prompt.
var errCancelled = errors.New("cancelled")

// confirmOrCancel asks a yes/no question on the terminal. Anything but an
// explicit yes cancels, which is the safe default for destructive commands.
func confirmOrCancel(question string) error {
	fmt.Printf("%s [y/N] ", question)
	reader := bufio.NewReader(os.Stdin)
	answer, err := reader.ReadString('\n')
	if err != nil && answer == "" {
		return errCancelled
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return nil
	}
	return errCancelled
}

func runForget(args []string) error {
	skipPrompt := hasFlag(args, "--yes", "-y", "yes")
	return withDevice(args, "forget", func(b *Bluez, d Device) error {
		if d.Path == "" {
			return fmt.Errorf("%s is not paired and not in range, so there is nothing to unpair. "+
				"Run 'bluemang known rm %s' to drop it from the remembered list", emph(d.DisplayName()), d.Address)
		}
		if !d.Paired && !d.Bonded {
			return fmt.Errorf("%s is not paired, so there is nothing to forget", emph(d.DisplayName()))
		}
		if !skipPrompt && isTerminal(os.Stdin) {
			question := fmt.Sprintf("Forget %s? You will have to pair it again.", emph(d.DisplayName()))
			if err := confirmOrCancel(question); err != nil {
				return err
			}
		}
		fmt.Printf("Forgetting %s...", emph(d.DisplayName()))
		if err := b.Forget(context.Background(), d); err != nil {
			return err
		}
		fmt.Printf("\n%s\n", paint(green, "Forgotten. Pair it again to reconnect."))
		return nil
	})
}

func runTrust(args []string, trusted bool) error {
	return withDevice(args, "trust", func(b *Bluez, d Device) error {
		if err := requirePresent(d); err != nil {
			return err
		}
		if err := b.SetTrusted(context.Background(), d, trusted); err != nil {
			return err
		}
		if trusted {
			fmt.Printf("%s will reconnect on its own from now on.\n", emph(d.DisplayName()))
		} else {
			fmt.Printf("%s will no longer reconnect on its own.\n", emph(d.DisplayName()))
		}
		return nil
	})
}

func runBlock(args []string, blocked bool) error {
	return withDevice(args, "block", func(b *Bluez, d Device) error {
		if err := requirePresent(d); err != nil {
			return err
		}
		if err := b.SetBlocked(context.Background(), d, blocked); err != nil {
			return err
		}
		if blocked {
			fmt.Printf("%s is blocked.\n", emph(d.DisplayName()))
		} else {
			fmt.Printf("%s is unblocked.\n", emph(d.DisplayName()))
		}
		return nil
	})
}

func runRename(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: bluemang rename <device> <new name>")
	}
	query := args[0]
	newName := strings.Join(args[1:], " ")
	return withDevice([]string{query}, "rename", func(b *Bluez, d Device) error {
		if strings.TrimSpace(newName) == "" {
			return errors.New("the new name cannot be empty")
		}
		if err := requirePresent(d); err != nil {
			return err
		}
		if err := b.Rename(context.Background(), d, newName); err != nil {
			return err
		}
		fmt.Printf("Renamed to %s.\n", emph(newName))
		return nil
	})
}

func runInfo(args []string) error {
	return withDevice(args, "info", func(b *Bluez, d Device) error {
		fmt.Printf("%s\n", paint(bold, d.DisplayName()))
		if d.Path == "" {
			k, _ := findKnown(d.Address)
			fmt.Printf("  %s\n", paint(dim, "not in range right now, last seen "+formatLastSeen(k.LastSeen)))
		}
		line := func(label, value string) {
			if value == "" {
				return
			}
			fmt.Printf("  %s %s\n", paint(dim, pad(label+":", 13)), value)
		}
		line("address", d.Address)
		line("type", d.Kind())
		line("adapter", string(d.Adapter))
		var states []string
		if d.Connected {
			states = append(states, paint(green, "connected"))
		}
		if d.Paired {
			states = append(states, paint(blue, "paired"))
		}
		if d.Bonded {
			states = append(states, paint(dim, "bonded"))
		}
		if d.Trusted {
			states = append(states, paint(dim, "trusted"))
		}
		if d.Blocked {
			states = append(states, paint(red, "blocked"))
		}
		line("state", strings.Join(states, ", "))
		if d.HasBattery {
			line("battery", fmt.Sprintf("%d%%", d.Battery))
		}
		if d.HasRSSI {
			line("signal", fmt.Sprintf("%d dBm (%s)", d.RSSI, signalLabel(d.RSSI)))
		}
		line("icon", d.Icon)
		return nil
	})
}

func runPower(args []string) error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	on, err := parseOnOff(args, "usage: bluemang power on|off")
	if err != nil {
		return err
	}
	a, err := b.Adapter()
	if err != nil {
		return err
	}
	if a.Powered == on {
		fmt.Printf("Bluetooth is already %s.\n", onOffWord(on))
		return nil
	}
	if err := b.SetPowered(context.Background(), on); err != nil {
		return err
	}
	fmt.Printf("Bluetooth is now %s.\n", onOffWord(on))
	return nil
}

func runDiscoverable(args []string) error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	on, err := parseOnOff(args, "usage: bluemang discoverable on|off")
	if err != nil {
		return err
	}
	if err := b.SetDiscoverable(context.Background(), on); err != nil {
		return err
	}
	if on {
		fmt.Println("This computer is now visible to other devices.")
	} else {
		fmt.Println("This computer is no longer visible to other devices.")
	}
	return nil
}

// withDevice resolves the device query from args and runs fn on it.
func withDevice(args []string, purpose string, fn func(*Bluez, Device) error) error {
	b, err := mustBlueZ()
	if err != nil {
		return err
	}
	defer b.Close()

	positional := withoutFlags(args)
	if len(positional) == 0 {
		return fmt.Errorf("which device do you want to %s? add a number from the list, a name, or a MAC address", purpose)
	}
	query := positional[0]

	pool := b.Devices()
	d, err := b.Resolve(query, pool)
	if err != nil {
		// A remembered device is still a valid target: the caller decides
		// whether it needs to be found again first.
		if k, ok := knownForResolve(query); ok {
			return fn(b, k)
		}
		return err
	}
	return fn(b, d)
}

func parseOnOff(args []string, usage string) (bool, error) {
	if len(args) == 0 {
		return false, errors.New(usage)
	}
	switch strings.ToLower(args[0]) {
	case "on", "1", "true", "yes", "enable":
		return true, nil
	case "off", "0", "false", "no", "disable":
		return false, nil
	}
	return false, errors.New(usage)
}

func onOffWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// withoutFlags drops option-like arguments so they can appear anywhere, e.g.
// "bluemang forget -y 2" and "bluemang forget 2 -y" behave the same.
func withoutFlags(args []string) []string {
	var out []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") && a != "-" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func hasFlag(args []string, names ...string) bool {
	for _, a := range args {
		for _, n := range names {
			if strings.EqualFold(a, n) {
				return true
			}
		}
	}
	return false
}

func emph(s string) string { return paint(bold, s) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, paint(red, "error:")+" "+err.Error())
	os.Exit(1)
}

func parseIndex(s string) (int, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if s == "" {
		return 0, errors.New("empty")
	}
	return strconv.Atoi(s)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func normaliseMAC(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", ":")
	s = strings.ReplaceAll(s, ".", "")
	return s
}

// spinner runs work while animating a progress line, then clears it.
func spinner(seconds int, work func() error) error {
	done := make(chan struct{})
	finished := make(chan error, 1)
	go func() { finished <- work() }()
	go func() {
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		start := time.Now()
		for i := 0; ; i++ {
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
				left := seconds - int(time.Since(start).Seconds())
				if left < 0 {
					left = 0
				}
				fmt.Printf("\r  %s  scanning, %ds left   ", paint(yellow, frames[i%len(frames)]), left)
			}
		}
	}()
	err := <-finished
	close(done)
	fmt.Print("\r\033[K")
	return err
}
