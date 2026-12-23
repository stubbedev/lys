import json

from PIL import ImageStat

gate_marker = "greeter-gate: the greeter may start"

modeset = re.compile(r"Set \[MODE:|Link \[CONNECTOR:|mode changed|active changed|enable changed|connectors changed|requires full modeset")


def whole_output(m, command):
    name = f"whole-output-{m.name}"
    m.succeed(f"{{ {command}; }} > /tmp/shared/{name}")
    return (m.shared_dir / name).read_text(errors="replace")


def dump(m, i):
    path = m.out_dir / f"{m.name}-handover-{i:04d}.ppm"
    m.send_monitor_command(f"screendump {path}")
    return path


background = (0, 0, 0)


taken_over = re.compile(r"greeter: the first frame on \S+ takes over the splash's: the logo at \((\d+),(\d+)\)-\((\d+),(\d+)\) on (\d+)x(\d+)")


def taken_over_logo(m):
    log = whole_output(m, "journalctl -b -t lys-login -o cat --no-pager")
    found = taken_over.findall(log)
    assert len(found) == 1, f"the greeter said {len(found)} times where it took the splash's logo over, want once"
    x0, y0, x1, y1, w, h = (int(n) for n in found[0])
    return (x0, y0, x1, y1), (w, h)


placed_line = re.compile(r'msg="placed the logo" output=\S+ at=\((\d+),(\d+)\)-\((\d+),(\d+)\) size=\((\d+),(\d+)\)')


def placed_logo(m, size):
    log = whole_output(m, "journalctl -b -u lys-splash-start -o cat --no-pager")
    boxes = {tuple(int(n) for n in found[:4]) for found in placed_line.findall(log) if (int(found[4]), int(found[5])) == size}
    assert len(boxes) == 1, f"lys-splash placed its logo on a {size[0]}x{size[1]} frame at {sorted(boxes)}, want one place"
    return boxes.pop()


def inside(box, outer):
    return outer[0] <= box[0] and outer[1] <= box[1] and box[2] <= outer[2] and box[3] <= outer[3]


greeter_logs = "journalctl -b --no-pager -o short-monotonic -u 'lys-splash*' -u splash -u lys-login -u greeter-gate -u user@998; journalctl -b --no-pager -o short-monotonic _UID=998 | tail -50"


greeter_background = (0x2a, 0x4a, 0x3a)
session_background = (0x30, 0x50, 0xa0)
console_framebuffer = "[fbcon]"


def screen_records(records, size, what, outputs=1):
    planes = sorted({r["plane"] for r in records if r.get("size") == size})
    assert len(planes) == outputs, f"{what}: planes {planes} scanned out {size[0]}x{size[1]} frames, want {outputs} primary planes"
    screens = []
    for primary in planes:
        shown = [r for r in records if r["plane"] == primary]
        on = f"{what} on plane {primary}"
        off = [r["line"] for r in shown if r["fb"] == 0]
        assert not off, f"{on}: the primary plane went dark: {off[:4]}"
        console = [r["line"] for r in shown if r.get("by") == console_framebuffer]
        assert not console, f"{on}: the kernel's console took the screen: {console[:4]}"
        unread = [r["line"] for r in shown if "mean" not in r]
        assert not unread, f"{on}: frames the watch could not read: {unread[:4]}"
        black = [r["line"] for r in shown if r["dark"] == 1000]
        assert not black, f"{on}: black frames: {black[:4]}"
        screens.append((on, shown))
    return screens


def blend_of(colour, a, b):
    seg = [b[i] - a[i] for i in range(3)]
    t = sum((colour[i] - a[i]) * seg[i] for i in range(3)) / sum(x * x for x in seg)
    return t, max(abs(colour[i] - (a[i] + t * seg[i])) for i in range(3))


def assert_fades(shown, a, b, what):
    start = next((i for i, r in enumerate(shown) if blend_of(r["mean"], a, b)[1] <= 4 and abs(blend_of(r["mean"], a, b)[0]) <= 0.02), None)
    assert start is not None, f"{what}: no frame shows {a} alone: {[r['line'] for r in shown[-8:]]}"
    last, between = 0.0, []
    for r in shown[start:]:
        t, off = blend_of(r["mean"], a, b)
        assert off <= 6 and -0.02 <= t <= 1.02, f"{what}: {r['line']} is no blend of {a} and {b}"
        assert t >= last - 0.02, f"{what}: {r['line']} steps back toward {a} from {last:.2f} of the way"
        if 0.05 < t < 0.95:
            between.append(r["line"])
        last = max(last, t)
    assert last >= 0.98, f"{what}: the frames end {last:.2f} of the way from {a} to {b}"
    assert between, f"{what}: the screen cuts from {a} to {b} with no frame between"
    return len(shown) - start, len(between)


def worst(crop, other):
    return max(high for _, high in ImageStat.Stat(ImageChops.difference(crop, other)).extrema)


# off_share is how much of a box a frame drawn as a blend of two others leaves
# off: the share of its pixels further than off_levels from the blend, and the
# furthest any pixel is. A fade is drawn with an 8-bit opacity and through the
# GPU's linear space, which leaves a few levels of rounding on a coarse frame;
# a frame that is not the blend at all leaves most of the box tens of levels
# off, which is what the hand-over defects look like (74 and 253 levels).
off_levels = 8
off_share = 0.01


def off_of(crop, blend):
    diff = ImageChops.difference(crop, blend).convert("L")
    histogram = diff.histogram()
    return sum(histogram[off_levels + 1:]) / max(1, sum(histogram)), max(high for _, high in ImageStat.Stat(diff).extrema)


def fade_of(crop, a, b):
    if differences(a, b) is None:
        return 1.0, off_of(crop, a)
    t, _ = blend_of(ImageStat.Stat(crop).mean, ImageStat.Stat(a).mean, ImageStat.Stat(b).mean)
    return t, off_of(crop, Image.blend(a, b, min(1.0, max(0.0, t))))


def assert_faded(frames, box, first, what):
    a, b = frames[first].crop(box), frames[-1].crop(box)
    assert_same(b, frames[-2].crop(box), f"the greeter's last two dumps in {box}, the frame it settles on")
    reached = 0.0
    for i in range(first, len(frames)):
        t, (share, worst_level) = fade_of(frames[i].crop(box), a, b)
        assert share <= off_share and -0.02 <= t <= 1.02, f"dump {i} of {len(frames)} is no fade from {what} in {box} to the greeter's frame: {share:.1%} of it is more than {off_levels} levels off ({worst_level} at worst) at {t:.2f} of the way, the greeter's first frame does not hold the splash's logo there"
        assert t >= reached - 0.02, f"dump {i} of {len(frames)} is {t:.2f} of the way from {what} to the greeter's frame in {box}, back from {reached:.2f}"
        reached = max(reached, t)
    assert reached >= 0.98, f"the frames end {reached:.2f} of the way from {what} in {box} to the greeter's"


def await_gate(m):
    m.wait_for_unit("lys-splash-read-write.service", timeout=seconds(90))
    m.wait_until_succeeds("systemctl show -P ActiveState greeter-gate | grep -qx activating", timeout=seconds(60))


def no_quit_unit(m, when):
    for unit in ("lys-splash-quit", "getty@tty1"):
        state = m.succeed(f"systemctl show -P ActiveState {unit}").strip()
        assert state == "inactive", f"{unit} is {state} {when}"


still_marker = 'msg="the picture holds still"'


faded_in_marker = "greeter: the form faded in over the splash's frame"


def markers(m, source, marker):
    return sum(marker in line for line in m.succeed(f"journalctl -b -o cat --no-pager {source}").splitlines())


def await_markers(m, source, marker, count=1):
    await_until(300, lambda: (None, None if markers(m, source, marker) >= count else f"`journalctl {source}` has not logged {marker!r} {count} times"))


def comes_to_rest(m, unit, *commands):
    before = markers(m, f"-u {unit}", still_marker)
    m.succeed(*commands)
    await_markers(m, f"-u {unit}", still_marker, before + 1)


def pause_still(m, unit):
    comes_to_rest(m, unit, "lys-splash pause-progress")


def hand_over(m):
    pid = m.succeed("cat /run/plymouth/pid").strip()
    pause_still(m, "lys-splash-start")
    splash = screenshot(m, "splash")
    content(splash, background)
    placed = placed_logo(m, splash.size)
    no_quit_unit(m, "under lys-login")

    watch_scanout(m)
    m.succeed("touch /run/greeter-go")
    paths = []
    quit_at = None
    deadline = time.monotonic() + 180
    while quit_at is None or len(paths) < quit_at + 40:
        paths.append(dump(m, len(paths)))
        time.sleep(0.04)
        if quit_at is None and len(paths) % 10 == 0 and m.execute(f"kill -0 {pid}")[0] != 0:
            quit_at = len(paths)
        assert time.monotonic() < deadline, f"the splash still runs 180s after lys-login was let start, {len(paths)} dumps in"
    await_markers(m, "-t lys-login", faded_in_marker)
    for _ in range(5):
        paths.append(dump(m, len(paths)))
        time.sleep(0.04)

    screen_records(scanned_out(m), splash.size, "the splash's hand-over")
    frames = [load(p) for p in paths]
    for i, frame in enumerate(frames):
        assert not black(frame), f"dump {i} of {len(frames)} is black"
    left = next((i for i, frame in enumerate(frames) if differences(frame, splash) is not None), None)
    assert left is not None, f"none of {len(frames)} dumps shows anything but the splash"
    again = [i for i in range(left, len(frames)) if differences(frames[i], splash) is None]
    assert not again, f"dumps {again[:8]} show the splash again after it began to leave in dump {left}"

    logo, size = taken_over_logo(m)
    assert size == splash.size, f"the greeter took the splash's frame over at {size}, the screen is {splash.size}"
    assert logo == placed, f"the greeter put the splash's logo at {logo}, the splash placed it at {placed}"
    last = [i for i in range(left, len(frames)) if inside(content(frames[i], background), logo)]
    assert last, f"no dump shows the splash's last frame, its logo alone in {logo}"
    picture = frames[last[0]]
    picture.save(m.out_dir / "splash-last.png")
    assert_same(picture.crop(logo), splash.crop(logo), f"the logo in {logo} as the splash left it against the splash before it left")
    assert_faded(frames, logo, last[0], "the splash's logo")
    frames[-1].save(m.out_dir / "greeter-last.png")
    print(f"{len(frames)} dumps: the splash until dump {left}, its logo alone in {logo} from dump {last[0]}, the greeter fading in over it after")

    kernel = whole_output(m, "dmesg --notime")
    assert gate_marker in kernel, "the gate left no mark in the kernel log"
    drm = [line for line in kernel[kernel.rindex(gate_marker):].splitlines()[1:] if "[drm:" in line]
    commits = [line for line in drm if "] committing " in line]
    assert commits, "nothing committed after the splash dropped master"
    assert commits[0].endswith(" nonblocking"), f"the first commit after the splash dropped master is not lys-wm's flip: {commits[0]}"
    modesets = [line for line in drm if modeset.search(line)]
    assert not modesets, f"the hand-over modeset: {modesets[:8]}"

    m.succeed("journalctl -b -u lys-splash-start -g 'msg=quitting mode=boot retain=true'")
    no_quit_unit(m, "after the hand-over")
    m.succeed("pgrep -u lys-greeter -f 'lys-login greet'")
    return splash, logo


def starts_beside_boot_jobs(m):
    busy = m.succeed("systemctl show -P ActiveState busy-boot").strip()
    assert busy in ("activating", "active"), f"busy-boot is {busy}: it does not keep a start job running while lys-login starts"
    activating, started = (int(m.succeed(f"systemctl show -P {p} lys-login").strip()) for p in ("InactiveExitTimestampMonotonic", "ExecMainStartTimestampMonotonic"))
    held = (started - activating) / 1e6
    print(f"lys-login's daemon started {held:.3f}s after its unit began to start")
    assert held < 2, f"lys-login's daemon started {held:.3f}s after its unit began to start, held behind busy-boot's start job"


def splash_quit_once(m, why):
    marker = "dm: quit the splash"
    quits = [line[line.index(marker):] for line in whole_output(m, "journalctl -b -t lys-login -o cat --no-pager").splitlines() if marker in line]
    assert quits == [f"dm: quit the splash: {why}"], f"the daemon quit the splash {quits}, want once as {why}"


def log_in(m, size, outputs=1):
    m.wait_until_succeeds("journalctl -b -t lys-login -o cat | grep -q 'greeter: ready: .* the username field'", timeout=seconds(60))
    m.succeed("echo 'lys-splash vm: alice logs in' > /dev/kmsg")
    watch_scanout(m)
    m.send_chars("alice\nlys-splash-vm\n")
    m.wait_until_succeeds("pgrep -u alice swaybg", timeout=seconds(120))

    def desktop():
        last = {r["plane"]: r for r in scanned_lines(m) if r.get("size") == size}
        if len(last) < outputs:
            return None, f"{len(last)} of {outputs} planes show {size[0]}x{size[1]} frames"
        unsettled = [r["line"] for r in last.values() if max(abs(c - w) for c, w in zip(r["mean"], session_background)) > 2]
        return None, f"the screen shows {unsettled}" if unsettled else None

    await_until(30, desktop)
    fades = [(on, assert_fades(shown, greeter_background, session_background, on)) for on, shown in screen_records(scanned_out(m), size, "the login", outputs)]
    m.wait_until_succeeds("journalctl -b -t lys-login -o cat | grep -q 'bound the framebuffer console .* again: a compositor replaced the greeter.s last frame'", timeout=seconds(60))
    bound = m.succeed("grep -l 'frame buffer device' /sys/class/vtconsole/*/name | xargs -n1 dirname | xargs -I{} cat {}/bind").split()
    assert bound and all(b == "1" for b in bound), f"the framebuffer console is not bound again once the desktop shows: {bound}"
    for on, (flips, between) in fades:
        print(f"{on}: {flips} flips from the greeter's last frame to the desktop, {between} of them between the two")


def survives_switch(m):
    daemon = m.succeed("systemctl show -P MainPID lys-login").strip()
    session = m.succeed("pgrep -u alice swaybg").strip()
    m.wait_until_fails("systemctl is-active --quiet user@$(id -u lys-greeter).service", timeout=seconds(60))
    m.succeed("/run/current-system/bin/switch-to-configuration test")
    m.succeed("systemctl start multi-user.target")
    state = m.succeed("systemctl show -P ActiveState lys-login").strip()
    assert state == "active", f"lys-login is {state} after a switch"
    after = m.succeed("systemctl show -P MainPID lys-login").strip()
    assert after == daemon, f"a switch replaced lys-login's daemon {daemon} with {after}"
    m.succeed(f"kill -0 {session}")
    no_quit_unit(m, "after a switch")


unbound_console = "msg=\"unbound the kernel's framebuffer console, so a switch to text mode leaves the frame on screen\""


def reboot_to_reset(m):
    m.execute("systemctl --no-block reboot", check_return=False, check_output=False)
    m.wait_for_console_text(r'msg="showing the splash" mode=reboot', timeout=seconds(30))
    await_until(180, lambda: (None, None if "paused" in m.send_monitor_command("info status") else "the VM has not paused at the reset"))
    stopped = m.wait_for_qmp_event(lambda e: e["event"] == "SHUTDOWN", timeout=seconds(10))
    assert stopped["data"]["reason"] == "guest-reset", f"the VM stopped for {stopped['data']}, not for the guest's reset"


def reboot_shows_splash(m, splash, logo):
    reboot_to_reset(m)
    rebooting = screenshot(m, "rebooting")
    console = m.get_console_log()
    assert 'msg="fading the status group out for the reset" mode=reboot' in console, "systemd-shutdown's hook never asked the reboot splash to fade its status group out"
    assert 'msg="the status group is gone, the frame stays until the reset" mode=reboot' in console, "the reboot splash did not finish fading its status group out before the reset"
    assert 'msg="the splash faded its status group out"' in console, "systemd-shutdown's hook did not hear the reboot splash finish its fade"
    assert unbound_console in console, "the reboot splash left the kernel's framebuffer console bound, so the exitrd's switch to text mode takes the screen"
    assert_same(rebooting.crop(logo), splash.crop(logo), f"the logo in {logo} at the reset against the splash's")
    shown = content(rebooting, background)
    assert inside(shown, logo), f"at the reset the screen shows {shown}, more than the logo in {logo}: the status group did not fade out"
    assert "msg=quitting mode=reboot" not in console, "the reboot splash quit before the reset"


def journal_entries(out):
    entries = []
    for line in filter(None, out.split("\n")):
        try:
            e = json.loads(line)
        except json.JSONDecodeError as err:
            raise ValueError(f"the journal has a line that is not JSON ({err}): {line!r}") from err
        if "__MONOTONIC_TIMESTAMP" not in e:
            continue
        msg = e.get("MESSAGE") or ""
        if isinstance(msg, list):
            msg = bytes(msg).decode(errors="replace")
        entries.append((int(e["__MONOTONIC_TIMESTAMP"]), e.get("UNIT") or e.get("_SYSTEMD_UNIT") or "", msg))
    return entries


def journal(m):
    return journal_entries(whole_output(m, "journalctl -b --no-pager -o json --output-fields=MESSAGE,UNIT,_SYSTEMD_UNIT"))


def when(entries, unit, pattern):
    for t, u, msg in entries:
        if (unit is None or u == unit) and re.search(pattern, msg):
            return t
    raise AssertionError(f"the journal has no {pattern!r}" + (f" from {unit}" if unit else ""))


def started(m, unit):
    return m.succeed(f"systemctl show -P ExecMainStartTimestampMonotonic {unit}").strip() not in ("", "0")


def in_order(m, *steps):
    entries = journal(m)
    times = [when(entries, unit, pattern) for unit, pattern in steps]
    for i in range(1, len(steps)):
        assert times[i - 1] < times[i], f"{steps[i]} at {times[i]}us came before {steps[i - 1]} at {times[i - 1]}us"


login_steps = [
    ("the greeter's PAM session is active", r"dm: the greeter: PAM opened logind session \S+, now active", 15),
    ("the greeter's compositor started", r"dm: the greeter: started ", 5),
    ("the greeter's first frame is on screen", r"dm: quit the splash: the greeter's first frame is on screen", None),
    ("the daemon stops the greeter", r"dm: stop the greeter: alice logged in", None),
    ("the greeter's PAM session closed", r"dm: the greeter: PAM closed its session", 15),
    ("the greeter's worker exited", r"dm: the greeter's worker exited", 5),
    ("the session's PAM opens", r"pam_unix\(lys-login:session\): session opened for user alice", 5),
    ("the session's PAM session is active", r"dm: the session of alice: PAM opened logind session \S+, now active", 15),
    ("the session's compositor started", r"dm: the session of alice: started ", 5),
]

# Both the greeter's worker and the splash log how long their own step took, so
# the two are placed by when they began, not by when they were answered.
leave_fade = r"dm: the greeter: the splash left the screen after (\d+)ms"
PAM_AFTER_FADE = r"dm: the greeter: its PAM open began (-?\d+)us after the splash's leave fade"


def began_beside_the_pam(m):
    """The splash's leave fade begins before the greeter's PAM open and is only
    waited for after it: both halves of what #711 moved out of ExecStartPre.

    The worker logs how long after the fade's start the PAM open began, on
    one monotonic clock: two journal lines' arrival times minus their whole
    milliseconds cannot order starts a few microseconds apart.
    """
    entries = journal(m)
    started = when(entries, None, r"dm: the greeter: started ")
    splash = when(entries, None, r'msg="recorded the last frame for whoever takes the screen over"')
    assert splash <= started, f"the splash answered at {splash}us, after the compositor started at {started}us"
    left, took = timed(entries, leave_fade)
    assert left <= started, f"the leave fade was waited for at {left}us, after the compositor started at {started}us"
    gap = gap_after_fade(entries)
    assert gap >= 0, f"the greeter's PAM open began {-gap}us before the splash's leave fade: the fade ran after it, not beside it"
    print(f"the leave fade began {gap / 1000:.3f} ms before the greeter's PAM open, and was waited for {took / 1000:.1f} ms after it began")


def gap_after_fade(entries):
    """The microseconds the greeter's PAM open began after the leave fade."""
    for _, _, msg in entries:
        found = re.search(PAM_AFTER_FADE, msg)
        if found:
            return int(found.group(1))
    raise AssertionError(f"the journal has no {PAM_AFTER_FADE!r}")


def timed(entries, pattern):
    """The monotonic time pattern was logged, and the milliseconds it names."""
    for t, _, msg in entries:
        found = re.search(pattern, msg)
        if found:
            return t, int(found.group(1)) * 1000
    raise AssertionError(f"the journal has no {pattern!r}")


# The session's worker readies all it can without the seat (its account, its
# environment, the watch on logind) while the greeter stops, and logs how long
# that took; the steps of the greeter's stop log theirs.
SESSION_READY = r"dm: the session of alice: ready to open after (\d+)ms"
greeter_stop_steps = [
    ("the greeter's compositor stopped", r"dm: the compositor of the greeter stopped after (\d+)ms"),
    ("the greeter's PAM session closed", r"dm: the greeter: PAM closed its session after (\d+)ms"),
    ("the greeter's worker exited", r"dm: the greeter's worker exited (\d+)ms after it was stopped"),
    ("the session's PAM session opened", r"dm: the session of alice: PAM opened its session after (\d+)ms"),
]


def readied_beside_the_greeters_stop(m):
    """The session's preparation runs while the greeter stops (#711), and its PAM
    session still opens only after the greeter's has closed.

    The second half is the ordering that must hold: opened earlier, two logind
    sessions would hold the VT at once while the greeter's compositor still
    held the seat's devices.
    """
    entries = journal(m)
    for what, pattern in greeter_stop_steps:
        _, took = timed(entries, pattern)
        print(f"{what}: took {took / 1000:.1f} ms")
    ready, ready_took = timed(entries, SESSION_READY)
    closed = when(entries, None, r"dm: the greeter: PAM closed its session")
    exited = when(entries, None, r"dm: the greeter's worker exited")
    opened = when(entries, None, r"pam_unix\(lys-login:session\): session opened for user alice")
    began = ready - ready_took
    assert began <= closed, (
        f"the session's preparation began at {began}us, after the greeter's PAM session closed at {closed}us: "
        "it ran after the greeter's stop, not beside it"
    )
    assert closed < opened and exited < opened, (
        f"the session's PAM opened at {opened}us, before the greeter's PAM session closed at {closed}us "
        f"or its worker exited at {exited}us: two logind sessions held the VT at once"
    )
    print(f"the session was readied in {ready_took / 1000:.1f} ms, beginning {(closed - began) / 1000:.1f} ms before the greeter's PAM session closed")


def login_breakdown(m):
    entries = journal(m)
    times = [(what, when(entries, None, pattern), bound) for what, pattern, bound in login_steps]
    for (before, t0, _), (after, t1, bound) in zip(times, times[1:]):
        took = (t1 - t0) / 1e6
        print(f"{after}: {took * 1000:.1f} ms after {before.removeprefix('the ')}")
        assert t0 <= t1, f"{after} at {t1}us came before {before} at {t0}us"
        assert bound is None or took < bound, f"{after} {took:.3f}s after {before.removeprefix('the ')}, over {bound}s"
    began_beside_the_pam(m)
    readied_beside_the_greeters_stop(m)


def failure_logs(m, logs):
    console = f"--- {m.name}'s console\n" + m.get_console_log()[-20000:]
    if not m.is_up():
        return console
    try:
        _, out = m.execute(f"{{ {logs}; }} 2>&1", timeout=seconds(30))
    except BaseException:
        return console
    return f"--- {m.name}: {logs}\n{out}"


@contextlib.contextmanager
def stage(m, name, logs="journalctl -b --no-pager -o short-monotonic -u 'lys-splash*' -u 'systemd-cryptsetup@*'"):
    try:
        yield
    except BaseException as e:
        print(failure_logs(m, logs))
        raise AssertionError(f"{m.name}: the {name} stage failed: {e}") from e


def encrypt(m, disks):
    m.wait_for_unit("lys-splash-read-write.service", timeout=seconds(120))
    for i, disk in enumerate(disks):
        m.succeed(
            f"echo -n {passphrase} | cryptsetup luksFormat -q --iter-time=1 {disk} -",
            f"echo -n {passphrase} | cryptsetup luksOpen -q {disk} crypt{i}",
            f"mkfs.ext4 -q /dev/mapper/crypt{i}",
        )
    m.succeed("/run/current-system/specialisation/luks/bin/switch-to-configuration boot", "sync")
    m.crash()
    m.start()


def await_passphrase_prompt(m):
    await_markers(m, "-u lys-splash-start", 'msg="showing a prompt" kind=password ')


def type_passphrase(m):
    await_passphrase_prompt(m)
    m.send_chars(passphrase + "\n")


def unlocked(m, mounts):
    m.switch_root()
    m.wait_for_unit("lys-splash-read-write.service", timeout=seconds(120))
    table = m.succeed("mount")
    for device, at in mounts:
        assert f"/dev/mapper/{device} on {at} type ext4" in table, f"/dev/mapper/{device} is not mounted on {at}:\n{table}"
