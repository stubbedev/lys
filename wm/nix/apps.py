import datetime as dt
import json

BAR = 30
INSET = 8
WORK_AREA = (0, BAR, 1280, 800 - BAR)


def windows():
    return {w["id"]: w for w in json.loads(machine.succeed(as_alice("lysctl window list --json")))}


def region_command(x, y, w, h):
    return as_alice(f"WAYLAND_DISPLAY={display} {params['region']} {x} {y} {w} {h}")


def region(x, y, w, h):
    digest, colors, first = machine.succeed(region_command(x, y, w, h)).split()
    return digest, int(colors), first


def wait_for_region(x, y, w, h, condition, timeout):
    machine.wait_until_succeeds(f"{region_command(x, y, w, h)} | awk '{condition}' | grep -q .", timeout=timeout)


def launch(name):
    machine.succeed(as_alice(f'lysctl compositor dispatch "exec {params["launchers"][name]}"'))


def focus_workspace(workspace):
    machine.succeed(as_alice(f"lysctl workspace focus {workspace}"))


def protocol_errors(name):
    return machine.execute(f"grep -i -e 'protocol error' -e 'wl_display.*error' /tmp/{name}.log")[1].strip()


def dump():
    print(machine.execute("for f in /tmp/*.log; do echo \"== $f\"; tail -30 \"$f\"; done")[1])
    print(machine.execute("journalctl -b --no-pager -t lys-wm | tail -60")[1])
    print(machine.execute(as_alice("lysctl window list --json") + " | jq -c '.[] | {id, app_id, title, rect}'")[1])


def inset(window):
    rect = window["rect"]
    return rect["x"] + INSET, rect["y"] + INSET, rect["width"] - 2 * INSET, rect["height"] - 2 * INSET


def drawn(name, id):
    def check(_):
        current = windows()
        assert id in current, f"{name} closed its window before drawing"
        return region(*inset(current[id]))[1] > 1

    retry(check, timeout=dt.timedelta(seconds=120))


def bar_drawn():
    wait_for_region(0, 0, 1280, BAR, "$2 > 1", 300)


def check_windows():
    checked = {}
    for workspace, name in enumerate(params["windows"], start=2):
        focus_workspace(workspace)
        wait_for_region(*WORK_AREA, "$2 == 1", 60)
        before = set(windows())
        launch(name)
        machine.wait_until_succeeds(
            as_alice("lysctl window list --json") + f" | jq -e 'map(.id) - {json.dumps(sorted(before))} | length > 0'",
            timeout=300,
        )
        [id] = [i for i in windows() if i not in before]
        drawn(name, id)
        window = windows()[id]
        rect = window["rect"]
        print(f"{name}: window {window['id']} {window['app_id']!r} {window['title']!r} at {rect}")
        assert rect["y"] >= BAR, f"{name} overlaps the bar's exclusive zone: {rect}"
        _, colors, _ = region(*inset(window))
        assert colors > 1, f"{name} drew nothing: its region has {colors} colour"
        checked[name] = window["id"]
    still = windows()
    for name, id in checked.items():
        assert id in still, f"{name} closed its window"
        errors = protocol_errors(name)
        assert not errors, f"{name} hit a protocol error: {errors}"


def check_notification():
    focus_workspace(1)
    launch("mako")
    machine.wait_until_succeeds(f"pgrep -u {USER} mako", timeout=60)
    digest, _, _ = region(880, BAR, 400, 200)
    launch("notify")
    wait_for_region(880, BAR, 400, 200, f"$1 != \"{digest}\"", 60)


def check_launcher(name):
    digest, _, _ = region(*WORK_AREA)
    launch(name)
    wait_for_region(*WORK_AREA, f"$1 != \"{digest}\"", 120)
    machine.wait_until_succeeds(as_alice("lysctl compositor layers --json") + " | jq -e 'any(.[]; .keyboard_interactivity == \"exclusive\")'", timeout=60)
    machine.send_key("esc")
    machine.wait_until_fails(f"pgrep -u {USER} {name}", timeout=60)


def check_lock():
    launch("swaylock")
    wait_for_region(2, 2, 4, 4, "$2 == 1 && $3 == \"336699\"", 120)
    machine.send_chars(f"{PASSWORD}\n")
    machine.wait_until_fails(f"pgrep -u {USER} swaylock", timeout=60)
    bar_drawn()


def requests(name, request):
    return int(machine.succeed(f"grep -c -E -e '-> {request}' /tmp/{name}.log || true").strip())


def check_fifo():
    focus_workspace(20)
    launch("vkcube")
    machine.wait_until_succeeds("grep -q 'vkcube exit=' /tmp/vkcube.log", timeout=300)
    status, ms = (int(field.split("=")[1]) for field in machine.succeed("grep 'vkcube exit=' /tmp/vkcube.log").split()[1:])
    set_barrier = requests("vkcube", r"wp_fifo_v1[@#][0-9]+\.set_barrier")
    wait_barrier = requests("vkcube", r"wp_fifo_v1[@#][0-9]+\.wait_barrier")
    print(f"vkcube: 300 FIFO frames in {ms} ms, {set_barrier} set_barrier, {wait_barrier} wait_barrier")
    assert status == 0, f"vkcube exited with {status}"
    assert set_barrier >= 250 and wait_barrier >= 250, "Mesa's WSI did not pace FIFO frames with wp_fifo_v1"
    errors = protocol_errors("vkcube")
    assert not errors, f"vkcube hit a protocol error: {errors}"


def randr(args=""):
    return as_alice(f"WAYLAND_DISPLAY={display} {params['wlr_randr']} {args}")


def check_randr():
    listing = machine.succeed(randr())
    print(listing)
    assert "Virtual-1" in listing, "wlr-randr does not list the output"
    outputs = as_alice("lysctl output list --json")
    machine.succeed(randr("--output Virtual-1 --scale 2"))
    machine.wait_until_succeeds(f"{outputs} | jq -e '.[0].scale == 2 and .[0].rect.width == 640'", timeout=30)
    machine.succeed(randr("--output Virtual-1 --mode 1024x768"))
    machine.wait_until_succeeds(f"{outputs} | jq -e '.[0].mode.width == 1024 and .[0].mode.height == 768'", timeout=30)
    machine.succeed(randr("--output Virtual-1 --mode 1280x800 --scale 1"))
    machine.wait_until_succeeds(f"{outputs} | jq -e '.[0].scale == 1 and .[0].mode.width == 1280'", timeout=30)
    machine.succeed(randr("--output Virtual-1 --transform 90"))
    machine.wait_until_succeeds(f"{outputs} | jq -e '.[0].transform == \"90\" and .[0].rect.width == 800 and .[0].rect.height == 1280'", timeout=30)
    machine.succeed(randr("--output Virtual-1 --transform normal"))
    machine.wait_until_succeeds(f"{outputs} | jq -e '.[0].transform == null and .[0].rect.width == 1280'", timeout=30)


try:
    check_randr()
    launch("waybar")
    bar_drawn()
    check_windows()
    check_notification()
    check_launcher("fuzzel")
    check_launcher("rofi")
    check_lock()
    check_fifo()
    for name in ["waybar", "mako", "fuzzel", "rofi", "swaylock"]:
        errors = protocol_errors(name)
        assert not errors, f"{name} hit a protocol error: {errors}"
except Exception:
    report_failure()
    dump()
    raise
