import datetime as dt
import json


def wmctl(args):
    return as_alice(f"lys-wmctl {args}")


def windows():
    return sorted(json.loads(machine.succeed(wmctl("windows"))), key=lambda w: w["id"])


def layout(ws):
    return [(w["id"], w["app_id"], w["workspace"], w["output"], w["rect"], w["floating"], w["fullscreen"], w["focused"]) for w in ws]


def dump():
    print(machine.execute("journalctl -b --no-pager -t lys-wm | tail -80")[1])
    print(machine.execute("for f in /tmp/*.log; do echo \"== $f\"; tail -20 \"$f\"; done")[1])
    print(machine.execute(wmctl("windows"))[1])


def screen_hash():
    return machine.succeed(as_alice(f"WAYLAND_DISPLAY={display} grim -t ppm -o Virtual-1 -") + " | sha256sum").split()[0]


def steady_hash():
    seen = [screen_hash()]

    def settled(_):
        seen.append(screen_hash())
        return seen[-1] == seen[-2]

    retry(settled, timeout=dt.timedelta(seconds=30))
    return seen[-1]


def wait_keyboards(count):
    machine.wait_until_succeeds(wmctl("devices") + f" | jq -e 'map(select(.capabilities | index(\"keyboard\"))) | length {count}'", timeout=60)


def worker():
    return machine.succeed("pgrep -x -n lys-wm-next || pgrep -x -n lys-wm").strip()


def typed_contains(text):
    machine.wait_until_succeeds(f"grep -q {text} /tmp/typed", timeout=30)


def type_into_focused(text):
    machine.succeed(as_alice(f"WAYLAND_DISPLAY={display} wtype {text}"))
    machine.succeed(as_alice(f"WAYLAND_DISPLAY={display} wtype -k Return"))


def flips():
    return sum(o["flips"] for o in json.loads(machine.succeed(wmctl("flips"))) if o["output"] == "Virtual-1")


def kms_errors():
    journal = machine.succeed("journalctl -b --no-pager -t lys-wm -o cat")
    return sum(1 for line in journal.splitlines() if "invalid argument" in line or "dropping frames" in line)


def check_kept(before, why):
    after = windows()
    assert layout(after) == layout(before), f"{why}: layout {layout(after)}, was {layout(before)}"
    for w in before:
        machine.succeed(f"kill -0 {w['pid']}")


try:
    machine.succeed(wmctl(f"dispatch exec {params['mako']}"))
    machine.wait_until_succeeds(as_alice("busctl --user status org.freedesktop.Notifications"), timeout=60)
    machine.succeed(wmctl(f"dispatch exec {params['notify']}"))
    machine.wait_until_succeeds(wmctl("layers") + " | jq -e 'any(.[]; .namespace == \"notifications\")'", timeout=60)
    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['typed']}"))
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'map(select(.app_id == \"typed\")) | length == 1'", timeout=60)
    machine.wait_until_succeeds("test -e /tmp/typed", timeout=30)
    machine.succeed(wmctl("dispatch workspace 2"))
    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['idle']}"))
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'length == 2'", timeout=60)
    machine.succeed(wmctl("dispatch workspace 1"))
    machine.wait_until_succeeds(wmctl("activewindow") + " | jq -e '.app_id == \"typed\"'", timeout=60)
    type_into_focused("beforeupgrade")
    typed_contains("beforeupgrade")

    before = windows()
    assert len(before) == 2, before
    old_worker = worker()
    holder = machine.succeed("pgrep -x -o lys-wm").strip()
    before_screen = steady_hash()

    status, output = machine.execute(wmctl(f"upgrade {params['bad']}") + " 2>&1")
    print(output)
    assert status == 1, f"a broken binary was taken, or its failure read as a refusal: {output}"
    assert "breaks on purpose" in output and "keeps running" in output, output
    check_kept(before, "the failed upgrade")
    assert worker() == old_worker, "the worker changed on a failed upgrade"
    assert steady_hash() == before_screen, "the screen changed across a failed upgrade"
    type_into_focused("afterfailure")
    typed_contains("afterfailure")
    before_screen = steady_hash()

    status, output = machine.execute(wmctl("upgrade /run/current-system/sw/bin/true") + " 2>&1")
    assert status == 1 and ("does not answer" in output or "not a handover" in output), output
    check_kept(before, "the refused upgrade")

    machine.succeed("cp -L $(command -v lys-wm) /tmp/lys-wm-next && chmod a+rx /tmp/lys-wm-next")
    print(machine.succeed(wmctl("upgrade /tmp/lys-wm-next") + " 2>&1"))
    assert machine.succeed("pgrep -x -o lys-wm").strip() == holder, "the session's holder changed"
    new_worker = machine.succeed("pgrep -x lys-wm-next").strip()
    assert machine.succeed(f"readlink /proc/{new_worker}/exe").strip() == "/tmp/lys-wm-next"
    machine.wait_until_fails(f"kill -0 {old_worker}", timeout=30)
    check_kept(before, "the upgrade")
    machine.succeed(f"grep -qx enabled /sys/class/drm/card*-Virtual-1/enabled")
    after_screen = steady_hash()
    assert after_screen == before_screen, "the screen changed across the upgrade"
    type_into_focused("afterupgrade")
    typed_contains("afterupgrade")

    machine.succeed("cp -L /tmp/lys-wm-next /tmp/lys-wm-fails && chmod a+rx /tmp/lys-wm-fails")
    for stage, wrapper in sorted(params["fails_at"].items()):
        before = windows()
        running = worker()
        errors = kms_errors()
        status, output = machine.execute(wmctl(f"upgrade {wrapper}") + " 2>&1")
        print(output)
        assert status != 0 and "keeps running" in output and f"killed the new lys-wm at {stage}" in output, f"{stage}: {output}"
        machine.wait_until_fails("pgrep -x lys-wm-fails", timeout=30)
        assert worker() == running, f"{stage}: the worker changed on a failed upgrade"
        check_kept(before, f"the upgrade killed at {stage}")
        flipped = flips()
        shown = screen_hash()
        type_into_focused(f"after{stage}")
        typed_contains(f"after{stage}")
        retry(lambda _: flips() > flipped, timeout=dt.timedelta(seconds=30))
        retry(lambda _: screen_hash() != shown, timeout=dt.timedelta(seconds=30))
        assert kms_errors() == errors, f"{stage}: the kept compositor's commits fail:\n" + machine.succeed("journalctl -b --no-pager -t lys-wm | tail -40")

    machine.send_key("meta_l-ret")
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'length == 3'", timeout=60)
    machine.send_key("ctrl-alt-f2")
    wait_keyboards("== 0")
    machine.send_key("ctrl-alt-f1")
    wait_keyboards("> 0")
    machine.wait_until_succeeds(as_alice(f"WAYLAND_DISPLAY={display} grim -o Virtual-1 /tmp/after-vt.png"), timeout=30)
    machine.send_key("meta_l-ret")
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'length == 4'", timeout=60)

    machine.succeed("cp -L /tmp/lys-wm-next /tmp/lys-wm-third && chmod a+rx /tmp/lys-wm-third")
    before = windows()
    print(machine.succeed(wmctl("upgrade /tmp/lys-wm-third") + " 2>&1"))
    machine.succeed("pgrep -x lys-wm-third")
    check_kept(before, "the second upgrade")

    machine.succeed(wmctl("dispatch workspace 3"))
    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['xterm']}"))
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'map(select(.app_id | test(\"XTerm|xterm\"))) | length == 1'", timeout=90)
    status, output = machine.execute(wmctl("upgrade /tmp/lys-wm-next") + " 2>&1")
    print(output)
    assert status == 4 and "refused, nothing changed: the X11 client XTerm (pid " in output and ") with a window is connected" in output and "drop-x11" in output, output
    machine.succeed("pgrep -u alice xterm")
    wayland_only = [w for w in windows() if "xterm" not in w["app_id"].lower()]
    print(machine.succeed(wmctl("upgrade --drop-x11 /tmp/lys-wm-next") + " 2>&1"))
    machine.wait_until_fails("pgrep -u alice xterm", timeout=30)
    kept = windows()
    assert [(w["id"], w["app_id"], w["workspace"], w["rect"]) for w in kept] == [(w["id"], w["app_id"], w["workspace"], w["rect"]) for w in wayland_only], f"dropping Xwayland: {kept}, was {wayland_only}"
    for w in wayland_only:
        machine.succeed(f"kill -0 {w['pid']}")
    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['xterm']}"))
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'map(select(.app_id | test(\"XTerm|xterm\"))) | length == 1'", timeout=90)
    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['bell']}"))
    machine.wait_until_succeeds("pgrep -u alice -x xprop", timeout=30)
    bell = int(machine.succeed("pgrep -u alice -x xprop").strip())
    machine.succeed("pkill -u alice xterm")
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'map(select(.app_id | test(\"XTerm|xterm\"))) | length == 0'", timeout=30)
    xwayland = machine.succeed("pgrep -u alice -x Xwayland").strip()
    machine.sleep(25)
    assert machine.succeed("pgrep -u alice -x Xwayland").strip() == xwayland, "Xwayland stopped while a client without a window was connected"
    machine.succeed(f"kill -0 {bell}")
    wayland_only = windows()
    print(machine.succeed(wmctl("upgrade /tmp/lys-wm-third") + " 2>&1"))
    machine.succeed("pgrep -x lys-wm-third")
    check_kept(wayland_only, "the upgrade that kept Xwayland for a client without a window")
    assert machine.succeed("pgrep -u alice -x Xwayland").strip() == xwayland, "Xwayland did not move with the session"
    machine.succeed(f"kill -0 {bell}")
    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['xterm']}"))
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'map(select(.app_id | test(\"XTerm|xterm\"))) | length == 1'", timeout=90)
    machine.succeed("pkill -u alice xterm")
    machine.wait_until_succeeds(wmctl("windows") + " | jq -e 'map(select(.app_id | test(\"XTerm|xterm\"))) | length == 0'", timeout=30)
    machine.succeed(f"kill {bell}")
    machine.wait_until_fails("pgrep -u alice -x Xwayland", timeout=45)

    machine.succeed(as_alice(f"lys-wmctl dispatch exec {params['probe']}"))
    machine.wait_until_succeeds("grep -q _NET_SUPPORTED /tmp/probe.log", timeout=30)
    machine.wait_until_fails("pgrep -u alice -x xprop", timeout=30)
    machine.succeed("pgrep -u alice -x Xwayland")
    wayland_only = windows()
    print(machine.succeed(wmctl("upgrade /tmp/lys-wm-next") + " 2>&1"))
    machine.succeed("pgrep -x lys-wm-next")
    machine.fail("pgrep -u alice -x Xwayland")
    check_kept(wayland_only, "the upgrade that dropped an Xwayland no client was connected to")

    machine.succeed("printf 'xwayland:\\n  enabled: false\\n' > /tmp/headless.yaml && chmod a+r /tmp/headless.yaml")
    machine.succeed(as_alice(params["headless"]) + " > /dev/null 2>&1 &")
    machine.wait_until_succeeds("ls /tmp/headless/lys-wm/*.sock", timeout=30)
    head_socket = machine.succeed("ls /tmp/headless/lys-wm/*.sock").strip()
    head_display = machine.succeed("ls /tmp/headless | grep -m1 '^wayland-[0-9]*$'").strip()
    machine.succeed(as_alice(f"{params['headless_foot']} {head_display}") + " > /dev/null 2>&1 &")
    machine.wait_until_succeeds(f"{as_alice(f'lys-wmctl --socket {head_socket} windows')} | jq -e 'length == 1'", timeout=60)
    first = json.loads(machine.succeed(as_alice(f"lys-wmctl --socket {head_socket} windows")))
    print(machine.succeed(as_alice(f"lys-wmctl --socket {head_socket} upgrade /tmp/lys-wm-third") + " 2>&1"))
    second = json.loads(machine.succeed(as_alice(f"lys-wmctl --socket {head_socket} windows")))
    assert layout(first) == layout(second), f"headless: {second}, was {first}"
    machine.succeed(f"kill -0 {first[0]['pid']}")
except Exception:
    report_failure()
    dump()
    raise
