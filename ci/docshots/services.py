"""The services the desktop in the manual's pictures talks to, on its private buses."""

import json
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, HTTPServer

import dbus

TEMPLATES = ("networkmanager", "upower", "bluez5", "logind", "upower_power_profiles_daemon")
MOCK = "org.freedesktop.DBus.Mock"


def start(bus, template):
    subprocess.Popen(
        [sys.executable, "-m", "dbusmock", "--system", "--template", template],
        stdout=subprocess.DEVNULL,
    )


def wait(bus, name):
    for _ in range(100):
        if bus.name_has_owner(name):
            return
        time.sleep(0.05)
    raise SystemExit(f"{name} did not start")


def add(bus, name, path, interface, properties):
    dbus.Interface(bus.get_object(name, path), MOCK).AddProperties(interface, properties)


def network(bus):
    wait(bus, "org.freedesktop.NetworkManager")
    nm = dbus.Interface(bus.get_object("org.freedesktop.NetworkManager", "/org/freedesktop/NetworkManager"), MOCK)
    nm.SetProperty("/org/freedesktop/NetworkManager", "org.freedesktop.NetworkManager", "WirelessEnabled", True)
    wifi = nm.AddWiFiDevice("wlan0", "wlan0", 100)
    ap = nm.AddAccessPoint(wifi, "home", "Lighthouse", "02:00:00:00:00:01", 2, 5180, 866000, 86, 0x100)
    for i, (ssid, strength) in enumerate((("Harbour Guest", 64), ("Birch Cafe", 47), ("Library", 31))):
        nm.AddAccessPoint(wifi, f"ap{i}", ssid, f"02:00:00:00:01:0{i}", 2, 2437, 144000, strength, 0x100)
    connection = nm.AddWiFiConnection(wifi, "home", "Lighthouse", "wpa-psk")
    active = nm.AddActiveConnection([wifi], connection, ap, "home", 2)
    name = "org.freedesktop.NetworkManager"
    add(bus, name, wifi, name + ".Device.Wireless", {"ActiveAccessPoint": dbus.ObjectPath(ap)})
    primary = {"PrimaryConnection": dbus.ObjectPath(active), "PrimaryConnectionType": "802-11-wireless"}
    add(bus, name, "/org/freedesktop/NetworkManager", name, primary)
    nm.SetGlobalConnectionState(70)
    nm.SetConnectivity(4)


def battery(bus):
    wait(bus, "org.freedesktop.UPower")
    up = dbus.Interface(bus.get_object("org.freedesktop.UPower", "/org/freedesktop/UPower"), MOCK)
    path = up.AddDischargingBattery("BAT0", "Battery", 78.0, dbus.Int64(5 * 3600 + 1200))
    name = "org.freedesktop.UPower"
    add(bus, name, path, name + ".Device", {"EnergyRate": 7.9, "EnergyFullDesign": 57.0})
    up.SetupDisplayDevice(2, 2, 78.0, 42.0, 54.0, 7.9, dbus.Int64(5 * 3600 + 1200), dbus.Int64(0), True, "battery-good-symbolic", 1)


def bluetooth(bus):
    wait(bus, "org.bluez")
    bluez = dbus.Interface(bus.get_object("org.bluez", "/org/bluez"), "org.bluez.Mock")
    bluez.AddAdapter("hci0", "lys")
    for address, name, icon in (
        ("02:00:00:00:02:01", "Studio Headphones", "audio-headphones"),
        ("02:00:00:00:02:02", "Travel Mouse", "input-mouse"),
    ):
        path = bluez.AddDevice("hci0", address, name)
        bluez.PairDevice("hci0", address)
        device = dbus.Interface(bus.get_object("org.bluez", path), MOCK)
        device.UpdateProperties("org.bluez.Device1", {"Icon": icon})
    bluez.ConnectDevice("hci0", "02:00:00:00:02:01")


def player():
    name, iface = "org.mpris.MediaPlayer2.harbour", "org.mpris.MediaPlayer2"
    subprocess.Popen([sys.executable, "-m", "dbusmock", "--session", name, "/org/mpris/MediaPlayer2", iface])
    session = dbus.SessionBus()
    wait(session, name)
    mock = dbus.Interface(session.get_object(name, "/org/mpris/MediaPlayer2"), MOCK)
    mock.AddProperties(iface, {"Identity": "Harbour", "CanQuit": False, "CanRaise": False, "HasTrackList": False})
    metadata = {
        "mpris:trackid": dbus.ObjectPath("/track/1"),
        "mpris:length": dbus.Int64(254_000_000),
        "mpris:artUrl": "file:///home/sam/Pictures/Hiking/Red hills.jpg".replace(" ", "%20"),
        "xesam:title": "Evening Walk",
        "xesam:artist": dbus.Array(["The Lighthouse Keepers"], signature="s"),
        "xesam:album": "Harbour Lights",
    }
    mock.AddProperties(
        iface + ".Player",
        {
            "PlaybackStatus": "Playing",
            "Metadata": dbus.Dictionary(metadata, signature="sv"),
            "Position": dbus.Int64(96_000_000),
            "Rate": 1.0,
            "MinimumRate": 1.0,
            "MaximumRate": 1.0,
            "Volume": 1.0,
            **{can: True for can in ("CanGoNext", "CanGoPrevious", "CanPlay", "CanPause", "CanSeek", "CanControl")},
        },
    )


ANSWER = """The warmest station is **Valley**, at 13.8 °C. Your program finds it in one pass:

```go
for _, r := range all[1:] {
	if r.Celsius > top.Celsius {
		top = r
	}
}
```

Two things worth knowing:

- An empty list returns `false`, so the caller has to check it.
- On a tie the *first* station wins, since the comparison is strict."""


class Ollama(BaseHTTPRequestHandler):
    def do_POST(self):
        self.rfile.read(int(self.headers["Content-Length"]))
        self.send_response(200)
        self.end_headers()
        for line in ANSWER.splitlines(keepends=True):
            self.wfile.write(json.dumps({"message": {"role": "assistant", "content": line}, "done": False}).encode() + b"\n")
        self.wfile.write(json.dumps({"done": True, "done_reason": "stop", "prompt_eval_count": 412, "eval_count": 128}).encode() + b"\n")

    def log_message(self, *_):
        pass


bus = dbus.SystemBus()
for template in TEMPLATES:
    start(bus, template)
threading.Thread(target=HTTPServer(("127.0.0.1", 11434), Ollama).serve_forever, daemon=True).start()
for fill in (network, battery, bluetooth):
    try:
        fill(bus)
    except dbus.DBusException as err:
        raise SystemExit(f"{fill.__name__}: {err}")
player()
print("ready", flush=True)
threading.Event().wait()
