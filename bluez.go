package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	bluezService      = "org.bluez"
	objectManager     = "org.freedesktop.DBus.ObjectManager"
	propsIface        = "org.freedesktop.DBus.Properties"
	adapterIface      = "org.bluez.Adapter1"
	deviceIface       = "org.bluez.Device1"
	batteryIface      = "org.bluez.Battery1"
	agentManager      = "org.bluez.AgentManager1"
	agentIface        = "org.bluez.Agent1"
	agentObjectPath   = "/org/bluez/bluemang"
	connectTimeout    = 40 * time.Second
	pairTimeout       = 90 * time.Second
	disconnectTimeout = 15 * time.Second
)

type Adapter struct {
	Path         dbus.ObjectPath
	Name         string
	Address      string
	Powered      bool
	Discovering  bool
	Discoverable bool
	Pairable     bool
}

func (a Adapter) Label() string {
	if a.Address == "" {
		return a.Name
	}
	return a.Name + " (" + a.Address + ")"
}

type Device struct {
	Path       dbus.ObjectPath
	Adapter    dbus.ObjectPath
	Alias      string
	Name       string
	Address    string
	Icon       string
	Paired     bool
	Bonded     bool
	Trusted    bool
	Blocked    bool
	Connected  bool
	RSSI       int
	HasRSSI    bool
	Battery    int
	HasBattery bool
	Class      uint32
}

func (d Device) DisplayName() string {
	if d.Alias != "" {
		return d.Alias
	}
	if d.Name != "" {
		return d.Name
	}
	return d.Address
}

func (d Device) Kind() string {
	icon := strings.TrimPrefix(d.Icon, "audio-")
	switch {
	case d.Icon == "":
		return "device"
	case strings.Contains(icon, "headset"), strings.Contains(icon, "headphone"):
		return "headphones"
	case icon == "card", strings.Contains(icon, "speaker"):
		return "speaker"
	case strings.Contains(icon, "video-display"), strings.Contains(icon, "video"):
		return "tv"
	case strings.Contains(icon, "phone"):
		return "phone"
	case strings.Contains(icon, "computer"):
		return "computer"
	case strings.Contains(icon, "mouse"):
		return "mouse"
	case strings.Contains(icon, "keyboard"):
		return "keyboard"
	case strings.Contains(icon, "gaming"), strings.Contains(icon, "gamepad"):
		return "gamepad"
	case strings.Contains(icon, "watch"):
		return "watch"
	}
	return icon
}

type Bluez struct {
	conn    *dbus.Conn
	objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
}

type agent struct{}

func (agent) Release() {}

func (agent) Cancel() {}

func (agent) RequestPinCode(device dbus.ObjectPath) (string, *dbus.Error) { return "0000", nil }

func (agent) DisplayPinCode(device dbus.ObjectPath, pin string) *dbus.Error { return nil }

func (agent) RequestPasskey(device dbus.ObjectPath) (uint32, *dbus.Error) { return 0, nil }

func (agent) DisplayPasskey(device dbus.ObjectPath, passkey uint32, entered uint16) *dbus.Error {
	return nil
}

func (agent) RequestConfirmation(device dbus.ObjectPath, passkey uint32) *dbus.Error {
	return nil
}

func (agent) RequestAuthorization(device dbus.ObjectPath) *dbus.Error { return nil }

func (agent) AuthorizeService(device dbus.ObjectPath, uuid string) *dbus.Error { return nil }

func OpenBluez() (*Bluez, error) {
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("cannot reach the system bus: %v\nthe bluetooth service needs D-Bus, try: sudo systemctl start bluetooth", err)
	}
	b := &Bluez{conn: conn}
	if err := b.Refresh(); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *Bluez) Close() {
	if b.conn != nil {
		_ = b.conn.Close()
	}
}

func (b *Bluez) Refresh() error {
	var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	err := b.conn.Object(bluezService, "/").Call(objectManager+".GetManagedObjects", 0).Store(&objs)
	if err != nil {
		return humanErr("cannot talk to the bluetooth service", err)
	}
	b.objects = objs
	return nil
}

func (b *Bluez) Adapters() []Adapter {
	var list []Adapter
	for path, ifaces := range b.objects {
		props, ok := ifaces[adapterIface]
		if !ok {
			continue
		}
		list = append(list, Adapter{
			Path:         path,
			Name:         vStr(props, "Alias"),
			Address:      vStr(props, "Address"),
			Powered:      vBool(props, "Powered"),
			Discovering:  vBool(props, "Discovering"),
			Discoverable: vBool(props, "Discoverable"),
			Pairable:     vBool(props, "Pairable"),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return list
}

func (b *Bluez) Adapter() (Adapter, error) {
	list := b.Adapters()
	if len(list) == 0 {
		return Adapter{}, errors.New("no bluetooth adapter found (is the controller enabled and unblocked? try: rfkill unblock bluetooth)")
	}
	return list[0], nil
}

func (b *Bluez) Devices() []Device {
	var list []Device
	for path, ifaces := range b.objects {
		props, ok := ifaces[deviceIface]
		if !ok {
			continue
		}
		d := Device{
			Path:      path,
			Adapter:   dbus.ObjectPath(vStr(props, "Adapter")),
			Alias:     vStr(props, "Alias"),
			Name:      vStr(props, "Name"),
			Address:   vStr(props, "Address"),
			Icon:      vStr(props, "Icon"),
			Paired:    vBool(props, "Paired"),
			Bonded:    vBool(props, "Bonded"),
			Trusted:   vBool(props, "Trusted"),
			Blocked:   vBool(props, "Blocked"),
			Connected: vBool(props, "Connected"),
		}
		if rssi, ok := props["RSSI"]; ok {
			if v, ok := rssi.Value().(int16); ok {
				d.RSSI = int(v)
				d.HasRSSI = true
			}
		}
		if class, ok := props["Class"]; ok {
			if v, ok := class.Value().(uint32); ok {
				d.Class = v
			}
		}
		if batt, ok := ifaces[batteryIface]; ok {
			if v, ok := batt["Percentage"].Value().(byte); ok {
				d.Battery = int(v)
				d.HasBattery = true
			}
		}
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Connected != list[j].Connected {
			return list[i].Connected
		}
		if list[i].Paired != list[j].Paired {
			return list[i].Paired
		}
		return strings.ToLower(list[i].DisplayName()) < strings.ToLower(list[j].DisplayName())
	})
	return list
}

func (b *Bluez) PairedDevices() []Device {
	var list []Device
	for _, d := range b.Devices() {
		if d.Paired || d.Bonded {
			list = append(list, d)
		}
	}
	return list
}

func (b *Bluez) Find(path dbus.ObjectPath) Device {
	for _, d := range b.Devices() {
		if d.Path == path {
			return d
		}
	}
	return Device{Path: path}
}

func (b *Bluez) Resolve(query string, pool []Device) (Device, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return Device{}, errors.New("which device? give a name, a number from the list, or a MAC address")
	}
	if n, err := parseIndex(q); err == nil {
		if d, ok := deviceAtIndex(n, pool); ok {
			return d, nil
		}
		if n < 1 || n > len(pool) {
			return Device{}, fmt.Errorf("no device number %d, the list has %s", n, plural(len(pool), "entry", "entries"))
		}
		return pool[n-1], nil
	}
	mac := normaliseMAC(q)
	looksLikeMAC := len(mac) >= 4 && isHexMAC(mac)
	lower := strings.ToLower(q)

	var exact, prefix, exactName, partial []Device
	for _, d := range pool {
		dm := normaliseMAC(d.Address)
		if looksLikeMAC {
			if dm == mac {
				exact = append(exact, d)
				continue
			}
			if strings.HasPrefix(dm, mac) {
				prefix = append(prefix, d)
				continue
			}
		}
		if strings.ToLower(d.DisplayName()) == lower {
			exactName = append(exactName, d)
			continue
		}
		if strings.Contains(strings.ToLower(d.DisplayName()), lower) {
			partial = append(partial, d)
		}
	}

	for _, group := range [][]Device{exact, exactName, prefix, partial} {
		if len(group) == 1 {
			return group[0], nil
		}
		if len(group) > 1 {
			return Device{}, ambiguous(query, group)
		}
	}
	return Device{}, fmt.Errorf("no device matches %q, run 'bluemang list --all' or 'bluemang scan' to see what is available", query)
}

// isHexMAC reports whether s only contains hex digits and MAC separators.
func isHexMAC(s string) bool {
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'A' && r <= 'F':
		case r == ':':
		default:
			return false
		}
	}
	return true
}

func ambiguous(query string, matches []Device) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%q matches more than one device:", query)
	for i, d := range matches {
		if i >= 8 {
			sb.WriteString("\n  ...")
			break
		}
		fmt.Fprintf(&sb, "\n  %-28s %s", clip(d.DisplayName(), 28), d.Address)
	}
	sb.WriteString("\nuse the MAC address to be precise")
	return errors.New(sb.String())
}

func (b *Bluez) Connect(ctx context.Context, d Device) error {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if d.Blocked {
		return errors.New("device is blocked, run 'bluemang unblock " + d.Address + "' first")
	}
	err := b.call(ctx, d.Path, deviceIface, "Connect")
	if err != nil && !isErrName(err, "org.bluez.Error.AlreadyConnected") {
		return humanErr("could not connect", err)
	}
	return b.waitBool(ctx, d.Path, "Connected", true)
}

func (b *Bluez) Disconnect(ctx context.Context, d Device) error {
	ctx, cancel := context.WithTimeout(ctx, disconnectTimeout)
	defer cancel()
	err := b.call(ctx, d.Path, deviceIface, "Disconnect")
	if err != nil && !isErrName(err, "org.bluez.Error.NotConnected") {
		return humanErr("could not disconnect", err)
	}
	return b.waitBool(ctx, d.Path, "Connected", false)
}

func (b *Bluez) Pair(ctx context.Context, d Device) error {
	ctx, cancel := context.WithTimeout(ctx, pairTimeout)
	defer cancel()
	if err := b.registerAgent(ctx); err != nil {
		return err
	}
	defer b.unregisterAgent(ctx)
	err := b.call(ctx, d.Path, deviceIface, "Pair")
	if err != nil && !isErrName(err, "org.bluez.Error.AlreadyExists") {
		return humanErr("pairing failed", err)
	}
	if err := b.SetTrusted(ctx, d, true); err != nil {
		return err
	}
	_ = b.Refresh()
	return nil
}

func (b *Bluez) Forget(ctx context.Context, d Device) error {
	adapter := d.Adapter
	if adapter == "" {
		a, err := b.Adapter()
		if err != nil {
			return err
		}
		adapter = a.Path
	}
	if err := b.call(ctx, adapter, adapterIface, "RemoveDevice", d.Path); err != nil {
		return humanErr("could not forget "+d.DisplayName(), err)
	}
	return nil
}

func (b *Bluez) SetTrusted(ctx context.Context, d Device, trusted bool) error {
	if err := b.setProp(ctx, d.Path, deviceIface, "Trusted", dbus.MakeVariant(trusted)); err != nil {
		return humanErr("could not update trust", err)
	}
	return nil
}

func (b *Bluez) Rename(ctx context.Context, d Device, name string) error {
	if err := b.setProp(ctx, d.Path, deviceIface, "Alias", dbus.MakeVariant(name)); err != nil {
		return humanErr("could not rename device", err)
	}
	return nil
}

func (b *Bluez) SetBlocked(ctx context.Context, d Device, blocked bool) error {
	adapter := d.Adapter
	if adapter == "" {
		a, err := b.Adapter()
		if err != nil {
			return err
		}
		adapter = a.Path
	}
	method := "BlockDevice"
	if !blocked {
		method = "UnblockDevice"
	}
	if err := b.call(ctx, adapter, adapterIface, method, d.Path); err != nil {
		return humanErr("could not update block state", err)
	}
	return nil
}

func (b *Bluez) SetPowered(ctx context.Context, on bool) error {
	a, err := b.Adapter()
	if err != nil {
		return err
	}
	if err := b.setProp(ctx, a.Path, adapterIface, "Powered", dbus.MakeVariant(on)); err != nil {
		return humanErr("could not power the adapter", err)
	}
	return nil
}

func (b *Bluez) SetDiscoverable(ctx context.Context, on bool) error {
	a, err := b.Adapter()
	if err != nil {
		return err
	}
	if err := b.setProp(ctx, a.Path, adapterIface, "Pairable", dbus.MakeVariant(on)); err != nil {
		return humanErr("could not set pairable mode", err)
	}
	if err := b.setProp(ctx, a.Path, adapterIface, "Discoverable", dbus.MakeVariant(on)); err != nil {
		return humanErr("could not set discoverable mode", err)
	}
	return nil
}

func (b *Bluez) Scan(ctx context.Context, duration time.Duration) error {
	a, err := b.Adapter()
	if err != nil {
		return err
	}
	if !a.Powered {
		return errors.New("bluetooth is powered off, run 'bluemang power on'")
	}
	filter := map[string]dbus.Variant{
		"Transport":     dbus.MakeVariant("auto"),
		"DuplicateData": dbus.MakeVariant(false),
	}
	_ = b.call(ctx, a.Path, adapterIface, "SetDiscoveryFilter", filter)
	if err := b.call(ctx, a.Path, adapterIface, "StartDiscovery"); err != nil && !isErrName(err, "org.bluez.Error.InProgress") {
		return humanErr("cannot start scanning", err)
	}
	defer b.call(context.Background(), a.Path, adapterIface, "StopDiscovery")
	select {
	case <-time.After(duration):
	case <-ctx.Done():
	}
	return nil
}

func (b *Bluez) registerAgent(ctx context.Context) error {
	// Export fails when the path is already exported from an earlier pairing in
	// the same process, which is fine: the agent is still there.
	if err := b.conn.Export(agent{}, dbus.ObjectPath(agentObjectPath), agentIface); err != nil &&
		!strings.Contains(err.Error(), "already exists") {
		return fmt.Errorf("cannot expose pairing agent: %v", err)
	}
	obj := b.conn.Object(bluezService, "/org/bluez")
	if err := obj.CallWithContext(ctx, agentManager+".RegisterAgent", 0, dbus.ObjectPath(agentObjectPath), "NoInputNoOutput").Err; err != nil {
		return humanErr("cannot register the pairing agent", err)
	}
	_ = obj.CallWithContext(ctx, agentManager+".RequestDefaultAgent", 0, dbus.ObjectPath(agentObjectPath)).Err
	return nil
}

func (b *Bluez) unregisterAgent(ctx context.Context) {
	obj := b.conn.Object(bluezService, "/org/bluez")
	_ = obj.CallWithContext(context.Background(), agentManager+".UnregisterAgent", 0, dbus.ObjectPath(agentObjectPath)).Err
}

func (b *Bluez) call(ctx context.Context, path dbus.ObjectPath, iface, method string, args ...any) error {
	return b.conn.Object(bluezService, path).CallWithContext(ctx, iface+"."+method, 0, args...).Err
}

func (b *Bluez) setProp(ctx context.Context, path dbus.ObjectPath, iface, name string, value dbus.Variant) error {
	return b.conn.Object(bluezService, path).CallWithContext(ctx, propsIface+".Set", 0, iface, name, value).Err
}

func (b *Bluez) waitBool(ctx context.Context, path dbus.ObjectPath, name string, want bool) error {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		var v dbus.Variant
		err := b.conn.Object(bluezService, path).CallWithContext(ctx, propsIface+".Get", 0, deviceIface, name).Store(&v)
		if err == nil {
			if b, ok := v.Value().(bool); ok && b == want {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			if want {
				return errors.New("the device did not connect in time, make sure it is switched on and in range")
			}
			return errors.New("the device did not disconnect in time")
		case <-ticker.C:
		}
	}
}

func humanErr(op string, err error) error {
	if err == nil {
		return nil
	}
	var derr dbus.Error
	if errors.As(err, &derr) {
		switch derr.Name {
		case "org.bluez.Error.NotReady":
			return fmt.Errorf("%s: bluetooth is off, run 'bluemang power on'", op)
		case "org.bluez.Error.InProgress":
			return fmt.Errorf("%s: already in progress, wait a moment and retry", op)
		case "org.bluez.Error.AuthenticationCanceled", "org.bluez.Error.AuthenticationRejected", "org.bluez.Error.AuthenticationFailed", "org.bluez.Error.AuthenticationTimeout":
			return fmt.Errorf("%s: the device rejected or never confirmed the pairing, put it in pairing mode and retry", op)
		case "org.freedesktop.DBus.Error.AccessDenied", "org.freedesktop.DBus.Error.AuthFailed":
			return fmt.Errorf("%s: permission denied, approve the policy prompt on your desktop or run as root", op)
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner":
			return fmt.Errorf("%s: the bluetooth service is not running, start it with: sudo systemctl start bluetooth", op)
		case "org.bluez.Error.DoesNotExist":
			return fmt.Errorf("%s: device not found, it may be out of range or unpaired", op)
		case "org.bluez.Error.NotSupported", "org.bluez.Error.NotAvailable":
			return fmt.Errorf("%s: not supported by this adapter or device", op)
		case "org.bluez.Error.NotConnected":
			return fmt.Errorf("%s: device is not connected", op)
		case "org.bluez.Error.AlreadyConnected":
			return nil
		case "org.bluez.Error.Failed":
			return fmt.Errorf("%s: the device refused or was unreachable, check that it is switched on, in range, and not connected to another host", op)
		case "org.bluez.Error.InvalidArguments":
			return fmt.Errorf("%s: invalid request for this device", op)
		}
		return fmt.Errorf("%s: %s", op, derr.Name)
	}
	return fmt.Errorf("%s: %v", op, err)
}

func isErrName(err error, name string) bool {
	var derr dbus.Error
	if errors.As(err, &derr) {
		return derr.Name == name
	}
	return false
}

func vStr(props map[string]dbus.Variant, key string) string {
	if v, ok := props[key]; ok {
		if s, ok := v.Value().(string); ok {
			return s
		}
	}
	return ""
}

func vBool(props map[string]dbus.Variant, key string) bool {
	if v, ok := props[key]; ok {
		if b, ok := v.Value().(bool); ok {
			return b
		}
	}
	return false
}
