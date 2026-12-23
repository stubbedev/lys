PROBE = params["id"]


def tray_list():
    return machine.succeed(as_alice("lys-shell systray list"))


def watcher(property):
    return as_alice(f"{params['busctl']} --user --json=short get-property org.kde.StatusNotifierWatcher /StatusNotifierWatcher org.kde.StatusNotifierWatcher {property}")


def item_names():
    return json.loads(machine.succeed(watcher("RegisteredStatusNotifierItems")))["data"]


def probe_item():
    for name in item_names():
        bus, _, path = name.partition("/")
        path = "/" + path if path else "/StatusNotifierItem"
        reply = machine.succeed(as_alice(f"{params['busctl']} --user --json=short get-property {bus} {path} org.kde.StatusNotifierItem Id"))
        if json.loads(reply)["data"] == PROBE:
            return bus, path
    return None


def centre_pixel(bus, path):
    reply = machine.succeed(as_alice(f"{params['busctl']} --user --json=short get-property {bus} {path} org.kde.StatusNotifierItem IconPixmap"))
    pixmaps = json.loads(reply)["data"]
    if len(pixmaps) != 1:
        return None
    width, height, data = pixmaps[0]
    o = 4 * (width * (height // 2) + width // 2)
    return data[o : o + 4] if o + 4 <= len(data) else None


def magenta_on_screen():
    shot = as_alice(f"WAYLAND_DISPLAY={display} grim -t ppm -o Virtual-1 -")
    return int(machine.succeed(f"{shot} | tail -n +4 | od -An -v -tx1 -w3 | awk '$0 == \" ff 00 ff\" {{ n++ }} END {{ print n + 0 }}'").strip())


def dump():
    print(machine.execute("cat /tmp/xembed-probe.log; journalctl -b --no-pager -t lys-wm | tail -40; journalctl -b --no-pager --user-unit lys-shell.service | tail -40")[1])


try:
    machine.wait_until_succeeds(f"{watcher('IsStatusNotifierHostRegistered')} | grep -q '\"data\":true'", timeout=120)
    assert PROBE not in tray_list(), f"the tray lists {PROBE} before it started: {tray_list()}"
    machine.succeed(as_alice(f'lysctl wm dispatch "exec {params["probe"]}"'))

    with subtest("the GtkStatusIcon is listed by lys-shell with its pixels"):
        machine.wait_until_succeeds(f"{as_alice('lys-shell systray list')} | grep -q '^  {PROBE}[ \"]'", timeout=120)
        item = wait_for("the probe's item registered with lys-shell's watcher", probe_item, 60)
        wait_for("the probe's opaque magenta in its IconPixmap", lambda: centre_pixel(*item) == [255, 255, 0, 255], 60)
        wait_for("the probe's magenta drawn in lys-shell's bar", lambda: magenta_on_screen() >= 16, 60)
        shown = [w for w in json.loads(machine.succeed(as_alice("lysctl window list --json"))) if PROBE in (w.get("app_id") or "").lower()]
        assert not shown, f"the docked icon shows as a window: {shown}"

    with subtest("activating the item through lys-shell clicks the GtkStatusIcon"):
        machine.succeed(as_alice(f"lys-shell systray activate {PROBE}"))
        machine.wait_until_succeeds(f"grep -qx activate {params['activations']}", timeout=60)

    with subtest("quitting the app removes its item"):
        machine.succeed(f"kill -TERM $(cat {params['pid']})")
        machine.wait_until_fails(f"kill -0 $(cat {params['pid']})", timeout=60)
        machine.wait_until_fails(f"{as_alice('lys-shell systray list')} | grep -q '^  {PROBE}[ \"]'", timeout=60)
        wait_for("the probe's item gone from lys-shell's watcher", lambda: probe_item() is None, 60)
        wait_for("the probe's magenta gone from lys-shell's bar", lambda: magenta_on_screen() == 0, 60)
except Exception:
    dump()
    raise
