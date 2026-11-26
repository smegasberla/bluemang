# bluemang

A friendly command line for Bluetooth on Linux. No MAC addresses to memorise, no
`bluetoothctl` menus, no raw D-Bus codes. Just names, numbers and plain English.

```
$ bluemang

Bluetooth  archlinux 10:A5:1D:7D:F0:E5
  controller: on · discoverable: no · pairable: yes

      NAME                            ADDRESS             TYPE         STATUS
  1   G435 Bluetooth Gaming Headset   40:58:99:56:8C:E0   headphones   paired, trusted
  2   soundcore P31i                  A4:C1:39:41:ED:1A   headphones   paired

  menu      bluemang menu          interactive picker
  connect   bluemang connect 1     connect device #1
  scan      bluemang scan          find new devices
  forget    bluemang forget 1      unpair device #1
```

## Install

One line, no sudo needed, installs to `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/smegasberla/bluemang/main/install.sh | sh
```

The script downloads the prebuilt binary for your architecture from the latest
release, and builds from source if Go is available and no release matches.

Prefer to read it first? Same thing, one step at a time:

```sh
curl -fsSL https://raw.githubusercontent.com/smegasberla/bluemang/main/install.sh -o install.sh
sh install.sh
```

Install system-wide instead of per-user:

```sh
curl -fsSL https://raw.githubusercontent.com/smegasberla/bluemang/main/install.sh -o install.sh
sudo PREFIX=/usr/local sh install.sh
```

Or straight from git:

```sh
git clone https://github.com/smegasberla/bluemang
cd bluemang
make install          # into ~/.local/bin
sudo make install PREFIX=/usr/local
```

Uninstall:

```sh
curl -fsSL https://raw.githubusercontent.com/smegasberla/bluemang/main/uninstall.sh | sh
```

## Requirements

- Linux with BlueZ (any modern distro already has it)
- The `bluetooth` service running: `sudo systemctl enable --now bluetooth`
- You do **not** need root. Bluemang talks to BlueZ over D-Bus as your user.

If a command fails with "permission denied", your distro is asking for
polkit approval: accept the desktop prompt, or run the command with `sudo`.

## Everyday use

```sh
bluemang                    # controller + paired devices
bluemang list               # paired devices, numbered
bluemang list --all         # everything BlueZ knows about
bluemang known              # everything ever seen, even out of range
bluemang scan               # look for devices in range for 15s
bluemang scan 30            # ...for 30s
bluemang info headphones    # full details on one device
```

## Connect and disconnect

```sh
bluemang connect 1                      # by number from the list
bluemang connect headphones             # by part of the name
bluemang connect A4:C1                  # by MAC or part of one
bluemang disconnect 1
bluemang pair soundcore                 # pair a new device and connect it
bluemang forget 2                       # unpair, asks first
bluemang forget 2 -y                    # unpair without asking
```

When the name matches more than one device, bluemang lists the candidates and
asks you to use the MAC instead of guessing.

Numbers stay put: the list you just saw is remembered, so `bluemang connect 2`
still means the device that was second, even if connecting something else moved
it up the list in the meantime.

## Manage

```sh
bluemang trust 1                # reconnect automatically from now on
bluemang untrust 1              # stop reconnecting automatically
bluemang block 2                # block the device entirely
bluemang unblock 2
bluemang rename 1 "My Headset"  # give it a nickname
bluemang power off              # turn the radio off
bluemang power on
bluemang discoverable on        # let other devices find this computer
bluemang discoverable off
```

## Remembered devices

BlueZ drops a device as soon as it stops advertising if it was never paired, so
the earbuds you scanned at breakfast are invisible by lunchtime and every command
makes you scan again. `bluemang` remembers what it sees.

```sh
bluemang known                  # everything ever seen, numbered, with when
bluemang known rm 1             # drop one (number, name or MAC)
bluemang known --clear          # start over
```

Every `scan` and `list` adds to this, and the file lives in
`~/.local/state/bluemang/known-devices.json` (honours `$XDG_STATE_HOME`), so it
survives a reboot and `rm -rf ~/.cache`.

The numbers in `bluemang known` work everywhere: `bluemang fix 1` means the row
printed as 1. If the device is not in range when a command needs it, `fix` and
`connect` look for it for a few seconds before giving up, which is what makes
`bluemang fix soundcore` work straight after coming home without any scanning.

## Interactive menu

No arguments to remember:

```sh
bluemang menu
```

Arrow keys move, `enter` acts, `q` quits. Each device shows the one thing that
makes sense for it: **Connect** when paired, **Disconnect** when connected,
**Pair** when in range, plus **Forget** for anything paired. Forgetting asks for
a second `enter`, so a stray keypress cannot unpair anything.

Options can go anywhere: `bluemang forget -y 2` and `bluemang forget 2 -y` are
the same.

## When sound stops working

This is the classic earbud problem: the soundcore P31i and friends connect, show
up as paired, and then play nothing, play out of one ear, or leave the microphone
on the laptop. Reconnecting does not help, because BlueZ is happy and the audio
server is the one stuck: the card keeps the profile it had before, and the
device is no longer the default output.

```sh
bluemang fix 1                  # disconnect, reset the audio card, reconnect, route sound
bluemang fix soundcore          # same, by name
```

What it does, in order:

1. disconnects so the audio card can be changed at all
2. takes the card off its profile and puts it back on **a2dp-sink**, or
   **headset-head-unit** if that is all the device offers
3. reconnects, which also rebuilds the AVRCP and hands-free links
4. makes the device the default output and unmutes it

`bluemang fix` is also in the menu, next to Forget. If the headphones still do
not come back, `bluemang forget <device>` and `bluemang pair <device>` is the
next step; that one asks for confirmation because the pairing is lost.

## Commands at a glance

| Command | What it does |
| --- | --- |
| `bluemang` / `status` | controller state and paired devices |
| `list` / `ls` | paired devices, numbered |
| `list --all` | include unpaired devices |
| `scan [seconds]` | discover devices in range |
| `info <device>` | details for one device |
| `connect` / `on` | connect a paired device |
| `disconnect` / `off` | disconnect |
| `pair` / `add` | pair, trust and connect |
| `forget` / `unpair` / `rm` | remove the pairing (asks first, `-y` skips) |
| `trust` / `untrust` | auto reconnect on or off |
| `block` / `unblock` | block a device |
| `rename <device> <name>` | set a nickname |
| `power on\|off` | radio on or off |
| `discoverable on\|off` | visible to other devices |
| `fix` / `repair` / `reset` | reconnect and reset the audio side |
| `known` / `saved` | devices seen before, numbered |
| `known rm <device>` | forget one remembered device |
| `known --clear` | forget all of them |
| `menu` / `ui` | interactive picker |
| `help` | the full list |

## Troubleshooting

**"no bluetooth adapter found"** — the radio is off or blocked.
`rfkill list` shows it, `rfkill unblock bluetooth` fixes it, then
`bluemang power on`.

**"cannot talk to the bluetooth service"** — start it:
`sudo systemctl enable --now bluetooth`.

**"the device refused or was unreachable"** — the device is off, out of range,
or already connected to another computer.

**Device pairs but never connects** — headphones usually need `bluemang trust`
once, and sometimes need to be disconnected from the other host they were last
used with.

## Development

```sh
make build      # ./bluemang
make test       # unit tests
make vet        # go vet
make install    # ~/.local/bin/bluemang
```

Layout: `bluez.go` is the BlueZ D-Bus layer, `render.go` the tables and colours,
`main.go` the commands, `menu.go` the interactive picker, `order.go` the
remembered numbering.

## License

MIT
