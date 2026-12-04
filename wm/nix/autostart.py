try:
    for name in params["started"]:
        machine.wait_for_file(f"/tmp/autostart-{name}", timeout=60)
        got = machine.succeed(f"cat /tmp/autostart-{name}").strip()
        assert got == display, f"{name} started with WAYLAND_DISPLAY={got!r}, the session's is {display!r}"
    machine.wait_until_succeeds(as_alice("systemctl --user is-active xdg-desktop-autostart.target"), timeout=30)
    for name in params["skipped"]:
        machine.fail(f"test -e /tmp/autostart-{name}")
except Exception:
    units = as_alice("systemctl --user list-units --all 'app-*' xdg-desktop-autostart.target lys-wm-session.target")
    print(machine.execute(f"{units}; {as_alice('journalctl --user -b --no-pager')} | tail -80")[1])
    raise
machine.succeed(f"{as_alice('systemctl --user show -p After xdg-desktop-autostart.target')} | grep -q lys-wm-session.target")

machine.succeed(as_alice(params["dispatch"]))
compositor = machine.succeed("pgrep -x lys-wm").split()[0]
own = machine.succeed(f"cat /proc/{compositor}/cgroup").strip()
for name in params["scoped"]:
    machine.wait_for_file(f"/tmp/scoped-{name}", timeout=60)
    pid = machine.succeed(f"cat /tmp/scoped-{name}").strip()
    unit = f"app-lys\\x2dwm-echo-{pid}.scope"
    try:
        machine.wait_until_succeeds(f"grep -qF '/app.slice/{unit}' /proc/{pid}/cgroup", timeout=30)
    except Exception:
        print(machine.execute(f"cat /proc/{pid}/cgroup; {as_alice('systemctl --user list-units --all')}; journalctl -b --no-pager -t lys-wm | tail -20")[1])
        raise
    assert machine.succeed(f"cat /proc/{pid}/cgroup").strip() != own, f"the {name} command shares lys-wm's cgroup {own}"
