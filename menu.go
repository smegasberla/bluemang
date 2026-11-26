package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type termState struct {
	saved *unix.Termios
}

func enterRaw() (*termState, error) {
	fd := int(os.Stdin.Fd())
	if !isTerminal(os.Stdin) {
		return nil, errors.New("the menu needs an interactive terminal, try the plain commands instead (bluemang help)")
	}
	saved, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, errors.New("cannot put the terminal in menu mode, try the plain commands instead (bluemang help)")
	}
	raw := *saved
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err != nil {
		return nil, err
	}
	return &termState{saved: saved}, nil
}

func (t *termState) restore() {
	if t == nil || t.saved == nil {
		return
	}
	_ = unix.IoctlSetTermios(int(os.Stdin.Fd()), unix.TCSETS, t.saved)
}

func readKey() (string, error) {
	buf := make([]byte, 3)
	n, err := os.Stdin.Read(buf[:1])
	if err != nil || n == 0 {
		return "", err
	}
	switch buf[0] {
	case 3:
		return "ctrl-c", nil
	case 13, 10:
		return "enter", nil
	case 'q', 'Q':
		return "q", nil
	case 27:
		n, _ := os.Stdin.Read(buf[1:])
		if n > 1 && buf[1] == '[' {
			switch buf[2] {
			case 'A':
				return "up", nil
			case 'B':
				return "down", nil
			}
		}
		return "esc", nil
	}
	return string(buf[0]), nil
}

type menuItem struct {
	label    string
	detail   string
	action   func() error
	okNotice string
	// confirm marks a destructive entry: selecting it asks once more first.
	confirm bool
}

// buildMenu returns the entries for the current bluetooth state. It is called
// before every draw so the list always reflects reality.
func buildMenu(b *Bluez) (Adapter, []menuItem) {
	a, _ := b.Adapter()
	items := deviceMenuItems(b, b.Devices())
	return a, append(items, globalMenuItems(b, a)...)
}

// deviceMenuItems gives each known device the one action that makes sense for
// it, plus Forget for anything already paired.
func deviceMenuItems(b *Bluez, devices []Device) []menuItem {
	var items []menuItem
	for _, dev := range devices {
		d := dev
		name := d.DisplayName()
		switch {
		case d.Connected:
			items = append(items, menuItem{
				label:    "Disconnect " + name,
				detail:   d.Address + " · " + d.Kind() + " · connected",
				okNotice: name + " disconnected",
				action:   func() error { return b.Disconnect(context.Background(), d) },
			})
		case d.Paired || d.Bonded:
			items = append(items, menuItem{
				label:    "Connect " + name,
				detail:   d.Address + " · " + d.Kind() + " · paired",
				okNotice: name + " connected",
				action:   func() error { return b.Connect(context.Background(), d) },
			})
		default:
			items = append(items, menuItem{
				label:    "Pair " + name,
				detail:   d.Address + " · " + d.Kind() + " · in range",
				okNotice: name + " paired and connected",
				action:   func() error { return b.Pair(context.Background(), d) },
			})
		}
		if d.Paired || d.Bonded {
			items = append(items, menuItem{
				label:    "Fix " + name,
				detail:   "no sound or crackling? reset the audio side",
				okNotice: name + " repaired, try playing something",
				action:   func() error { return fixDevice(b, d) },
			})
			items = append(items, menuItem{
				label:    "Forget " + name,
				detail:   "unpair " + d.Address,
				okNotice: name + " forgotten",
				confirm:  true,
				action:   func() error { return b.Forget(context.Background(), d) },
			})
		}
	}
	return items
}

func globalMenuItems(b *Bluez, a Adapter) []menuItem {
	powerDetail := "currently off"
	if a.Powered {
		powerDetail = "currently on"
	}
	discDetail := "this computer is hidden"
	if a.Discoverable {
		discDetail = "this computer is visible"
	}
	return []menuItem{
		{
			label:    "Scan for devices",
			detail:   "15 seconds, finds anything in range",
			okNotice: "scan finished",
			action: func() error {
				if err := b.Scan(context.Background(), 15*time.Second); err != nil {
					return err
				}
				return b.Refresh()
			},
		},
		{
			label:    "Turn bluetooth on or off",
			detail:   powerDetail,
			okNotice: "power toggled",
			action:   func() error { return b.SetPowered(context.Background(), !a.Powered) },
		},
		{
			label:    "Make this computer discoverable",
			detail:   discDetail,
			okNotice: "discoverable toggled",
			action:   func() error { return b.SetDiscoverable(context.Background(), !a.Discoverable) },
		},
		{label: "Quit", detail: "or press q"},
	}
}

func runMenu() error {
	term, err := enterRaw()
	if err != nil {
		return err
	}
	defer term.restore()

	b, err := OpenBluez()
	if err != nil {
		return err
	}
	defer b.Close()

	cursor := 0
	notice := ""
	noticeColor := green
	pending := ""

	draw := func() {
		_ = b.Refresh()
		a, items := buildMenu(b)

		var sb strings.Builder
		sb.WriteString("\033[2J\033[H")
		fmt.Fprint(&sb, captureOutput(func() { printAdapter(a) }))

		sb.WriteString("\n")
		if cursor >= len(items) {
			cursor = len(items) - 1
		}
		if cursor < 0 {
			cursor = 0
		}
		for i, it := range items {
			if i == cursor {
				fmt.Fprintf(&sb, "%s %s", paint(cyan, " ❯"), paint(bold, it.label))
			} else {
				fmt.Fprintf(&sb, "   %s", it.label)
			}
			if it.detail != "" {
				fmt.Fprintf(&sb, "  %s", paint(dim, it.detail))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
		if notice != "" {
			fmt.Fprintf(&sb, "  %s\n\n", paint(noticeColor, notice))
		}
		if pending != "" {
			fmt.Fprintf(&sb, "  %s", paint(yellow, pending))
		} else {
			fmt.Fprint(&sb, paint(dim, "  ↑ ↓ move   enter select   q quit"))
		}
		fmt.Print(sb.String())
	}

	for {
		draw()
		key, err := readKey()
		if err != nil {
			fmt.Print("\033[2J\033[H")
			return nil
		}
		if pending != "" && key != "enter" {
			pending = ""
		}
		switch key {
		case "q", "esc", "ctrl-c":
			fmt.Print("\033[2J\033[H")
			return nil
		case "up", "k":
			cursor--
			notice = ""
			continue
		case "down", "j":
			cursor++
			notice = ""
			continue
		}
		if key != "enter" {
			notice = ""
			continue
		}

		_, items := buildMenu(b)
		if cursor < 0 || cursor >= len(items) {
			continue
		}
		it := items[cursor]
		if it.action == nil {
			fmt.Print("\033[2J\033[H")
			return nil
		}
		if it.confirm && pending == "" {
			pending = "press enter again to confirm, any other key cancels"
			continue
		}
		pending = ""
		noticeColor = green
		notice = "working, please wait..."
		draw()
		if err := it.action(); err != nil {
			notice = "✖ " + err.Error()
			noticeColor = red
		} else {
			notice = "✔ " + it.okNotice
			noticeColor = green
		}
		_ = b.Refresh()
	}
}
