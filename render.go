package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	reset  = "\033[0m"
	bold   = "\033[1m"
	dim    = "\033[2m"
	red    = "\033[31m"
	green  = "\033[32m"
	yellow = "\033[33m"
	blue   = "\033[34m"
	cyan   = "\033[36m"
	gray   = "\033[90m"
)

var colorEnabled = isTerminal(os.Stdout)

func paint(color, text string) string {
	if !colorEnabled || color == "" {
		return text
	}
	return color + text + reset
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// cell keeps the plain text for measuring and the styled text for printing, so
// columns stay aligned even when colours are on.
type cell struct {
	plain  string
	styled string
}

func plainCell(text string) cell {
	return cell{plain: text, styled: text}
}

func coloredCell(text, color string) cell {
	return cell{plain: text, styled: paint(color, text)}
}

func statusCell(d Device) cell {
	type part struct{ text, color string }
	var parts []part
	switch {
	case d.Blocked:
		parts = append(parts, part{"blocked", red})
	case d.Connected:
		parts = append(parts, part{"connected", green})
	case d.Paired || d.Bonded:
		parts = append(parts, part{"paired", blue})
	default:
		parts = append(parts, part{"unpaired", gray})
	}
	if d.Trusted && !d.Blocked {
		parts = append(parts, part{"trusted", dim})
	}
	if d.HasBattery {
		parts = append(parts, part{strconv.Itoa(d.Battery) + "% battery", dim})
	}
	if d.HasRSSI && !d.Connected && !d.Paired {
		parts = append(parts, part{"signal " + signalLabel(d.RSSI), dim})
	}

	var plain, styled []string
	for _, p := range parts {
		plain = append(plain, p.text)
		styled = append(styled, paint(p.color, p.text))
	}
	return cell{
		plain:  strings.Join(plain, ", "),
		styled: strings.Join(styled, paint(gray, ", ")),
	}
}

func signalLabel(rssi int) string {
	switch {
	case rssi >= -55:
		return "strong"
	case rssi >= -70:
		return "good"
	case rssi >= -85:
		return "weak"
	}
	return "far"
}

func renderTable(headers []string, rows [][]cell) string {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len(h)
	}
	for _, row := range rows {
		for i, c := range row {
			if i < len(widths) && len(c.plain) > widths[i] {
				widths[i] = len(c.plain)
			}
		}
	}

	var lines []string
	var head strings.Builder
	head.WriteString("  ")
	for i, h := range headers {
		head.WriteString(paint(dim, strings.ToUpper(h)))
		head.WriteString(strings.Repeat(" ", max(0, widths[i]-len(h))))
		if i < len(headers)-1 {
			head.WriteString("   ")
		}
	}
	lines = append(lines, strings.TrimRight(head.String(), " "))

	for _, row := range rows {
		var line strings.Builder
		line.WriteString("  ")
		for i, c := range row {
			if i >= len(widths) {
				break
			}
			line.WriteString(c.styled)
			if i < len(row)-1 {
				line.WriteString(strings.Repeat(" ", max(0, widths[i]-len(c.plain))))
				line.WriteString("   ")
			}
		}
		lines = append(lines, strings.TrimRight(line.String(), " "))
	}
	return strings.Join(lines, "\n") + "\n"
}

func pad(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

func clip(s string, width int) string {
	if len(s) <= width {
		return s
	}
	if width <= 1 {
		return s[:width]
	}
	return s[:width-1] + "…"
}

func deviceRows(devices []Device, numbered bool) [][]cell {
	rows := make([][]cell, 0, len(devices))
	for i, d := range devices {
		var row []cell
		if numbered {
			row = append(row, coloredCell(strconv.Itoa(i+1), dim))
		}
		row = append(row,
			plainCell(clip(d.DisplayName(), 34)),
			coloredCell(d.Address, gray),
			coloredCell(d.Kind(), cyan),
			statusCell(d),
		)
		rows = append(rows, row)
	}
	return rows
}

func printDevices(devices []Device, numbered bool) {
	headers := []string{"", "name", "address", "type", "status"}
	if !numbered {
		headers = headers[1:]
	} else {
		saveNumbering(devices)
	}
	fmt.Print(renderTable(headers, deviceRows(devices, numbered)))
}

func printAdapter(a Adapter) {
	state := paint(green, "on")
	if !a.Powered {
		state = paint(red, "off")
	}
	name := a.Name
	if name == "" {
		name = "adapter"
	}
	fmt.Printf("%s  %s %s\n", paint(bold, "Bluetooth"), name, paint(gray, a.Address))
	fmt.Printf("  controller: %s", state)
	if a.Powered {
		if a.Discoverable {
			fmt.Printf(" · discoverable: %s", paint(green, "yes"))
		} else {
			fmt.Printf(" · discoverable: %s", paint(gray, "no"))
		}
		if a.Pairable {
			fmt.Printf(" · pairable: %s", paint(green, "yes"))
		}
		if a.Discovering {
			fmt.Printf(" · %s", paint(yellow, "scanning now"))
		}
	}
	fmt.Println()
}

func printHints() {
	fmt.Println()
	fmt.Println(paint(dim, "  menu      bluemang menu          interactive picker"))
	fmt.Println(paint(dim, "  connect   bluemang connect 1     connect device #1"))
	fmt.Println(paint(dim, "  scan      bluemang scan          find new devices"))
	fmt.Println(paint(dim, "  forget    bluemang forget 1      unpair device #1"))
}
