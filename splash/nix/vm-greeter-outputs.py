machine.wait_for_unit("vkms-outputs.service", timeout=seconds(60))

with logs_on_failure(machine, greeter_logs):
    machine.succeed("udevadm settle --timeout=10")
    machine.succeed("systemd-run --no-ask-password --unit=splash -p Type=notify lys-splash --mode=boot")
    pause_still(machine, "splash")
    splash = grab(machine, "/dev/dri/card0", "splash")
    assert sorted(splash) == ["Virtual-1", "Virtual-2"], f"the splash lit {sorted(splash)}"
    for output, shot in splash.items():
        content(shot, (0, 0, 0))

    machine.succeed("touch /run/greeter-go")
    machine.wait_until_succeeds("journalctl -b -u splash -g 'msg=quitting mode=boot retain=true'", timeout=seconds(300))
    for output in splash:
        machine.wait_until_succeeds(f"journalctl -b -t lys-login -o cat | grep -qF \"greeter: the form faded in over the splash's frame on {output}\"", timeout=seconds(300))

    shots = [grab(machine, "/dev/dri/card0", "greeter0")]
    still = [output for output in splash if differences(shots[0][output], splash[output]) is None]
    assert not still, f"{still} still show the splash once the greeter faded in over it"

    def settled():
        shots.append(grab(machine, "/dev/dri/card0", f"greeter{len(shots)}"))
        changed = [output for output in splash if differences(shots[-1][output], shots[-2][output]) is not None]
        return shots[-1], f"{changed} still change" if changed else None

    for output, shot in await_until(300, settled).items():
        shot.save(machine.out_dir / f"greeter-{output}.png")
    held = machine.execute("journalctl -b -g 'no client drew on'")
    assert held[0] != 0, f"lys-wm gave up on a frame no client drew over: {held[1]}"

    greeter_log = machine.succeed("journalctl -b -t lys-login -o cat --no-pager")
    fell_back = [line for line in greeter_log.splitlines() if "the splash's background without its logo" in line]
    assert not fell_back, f"the greeter fell back to the splash's background: {fell_back}"
    took = dict(re.findall(r"greeter: the first frame on (\S+) takes over the splash's: the logo at \S+ on (\d+x\d+)", greeter_log))
    want = {"Virtual-1": "1024x768", "Virtual-2": "768x1024"}
    assert took == want, f"the greeter took the splash's logo over on {took}, want {want}: lys-wm turns Virtual-2 by its panel orientation as the splash does"

    log_in(machine, splash["Virtual-1"].size, outputs=len(splash))
