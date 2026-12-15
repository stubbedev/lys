{
  pkgs,
  vm,
  ...
}: let
  user = "lena";
  password = "lys-lock-vm";
  python = pkgs.python3.withPackages (ps: [ps.dbus-python ps.pygobject3]);

  fakeFprintd = pkgs.writeScript "lys-login-vm-fake-fprintd" ''
    #!${python}/bin/python3
    import dbus
    import dbus.mainloop.glib
    import dbus.service
    from gi.repository import GLib

    BUS = "net.reactivated.Fprint"
    DEVICE = "net.reactivated.Fprint.Device"
    LOG = "/tmp/lys-login/fprintd.log"


    def record(line):
        with open(LOG, "a") as f:
            f.write(line + "\n")


    class Manager(dbus.service.Object):
        @dbus.service.method(BUS + ".Manager", out_signature="o")
        def GetDefaultDevice(self):
            return "/net/reactivated/Fprint/Device/0"


    class Device(dbus.service.Object):
        @dbus.service.method(DEVICE, in_signature="s", out_signature="as")
        def ListEnrolledFingers(self, user):
            record("list " + user)
            return ["right-index-finger"]

        @dbus.service.method(DEVICE, in_signature="s")
        def Claim(self, user):
            record("claim " + user)

        @dbus.service.method(DEVICE)
        def Release(self):
            record("release")

        @dbus.service.method(DEVICE, in_signature="s")
        def VerifyStart(self, finger):
            record("start " + finger)

        @dbus.service.method(DEVICE)
        def VerifyStop(self):
            record("stop")

        @dbus.service.signal(DEVICE, signature="sb")
        def VerifyStatus(self, result, done):
            pass

        @dbus.service.method("dev.stubbe.FakeFprint", in_signature="s")
        def Scan(self, result):
            record("scan " + result)
            self.VerifyStatus(result, True)


    dbus.mainloop.glib.DBusGMainLoop(set_as_default=True)
    bus = dbus.SystemBus()
    name = dbus.service.BusName(BUS, bus)
    Manager(bus, "/net/reactivated/Fprint/Manager")
    Device(bus, "/net/reactivated/Fprint/Device/0")
    record("ready")
    GLib.MainLoop().run()
  '';

  fakePlayer = pkgs.writeScript "lys-login-vm-fake-player" ''
    #!${python}/bin/python3
    import dbus
    import dbus.mainloop.glib
    import dbus.service
    from gi.repository import GLib

    PLAYER = "org.mpris.MediaPlayer2.Player"
    PROPS = "org.freedesktop.DBus.Properties"


    class Player(dbus.service.Object):
        status = "Playing"

        @dbus.service.method(PLAYER)
        def PlayPause(self):
            self.status = "Paused" if self.status == "Playing" else "Playing"

        @dbus.service.method(PROPS, in_signature="s", out_signature="a{sv}")
        def GetAll(self, iface):
            if iface == PLAYER:
                return {
                    "PlaybackStatus": self.status,
                    "CanGoNext": True,
                    "Metadata": dbus.Dictionary({"xesam:title": "Blue in Green", "xesam:artist": dbus.Array(["Miles Davis"], signature="s")}, signature="sv"),
                }
            return {"Identity": "Fake"}

        @dbus.service.method(PROPS, in_signature="ss", out_signature="v")
        def Get(self, iface, prop):
            return self.GetAll(iface)[prop]


    dbus.mainloop.glib.DBusGMainLoop(set_as_default=True)
    bus = dbus.SessionBus()
    name = dbus.service.BusName("org.mpris.MediaPlayer2.fake", bus)
    Player(bus, "/org/mpris/MediaPlayer2")
    GLib.MainLoop().run()
  '';

  fprintdPolicy = pkgs.writeTextDir "share/dbus-1/system.d/lys-login-vm-fprintd.conf" ''
    <!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-BUS Bus Configuration 1.0//EN"
     "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
    <busconfig>
      <policy user="root">
        <allow own="net.reactivated.Fprint"/>
      </policy>
      <policy context="default">
        <allow send_destination="net.reactivated.Fprint"/>
      </policy>
    </busconfig>
  '';

  sessionAgent = pkgs.writeShellScript "lys-login-vm-lock-agent" ''
    ${fakePlayer} &
    touch /tmp/lys-login/session-ready
    until [ -e /tmp/lys-login/end-session ]; do
      if [ -e /tmp/lys-login/lock-now ]; then
        rm -f /tmp/lys-login/lock-now
        lys-login lock > /tmp/lys-login/lock.out 2> /tmp/lys-login/lock.err
        echo $? > /tmp/lys-login/lock.rc
      fi
      if [ -e /tmp/lys-login/standby-now ]; then
        rm -f /tmp/lys-login/standby-now
        : > /tmp/lys-login/standby.in
        lys-login lock --standby < <(tail -f /tmp/lys-login/standby.in) > /tmp/lys-login/lock.out 2> /tmp/lys-login/lock.err
        echo $? > /tmp/lys-login/lock.rc
      fi
      if [ -e /tmp/lys-login/standby-ends ]; then
        rm -f /tmp/lys-login/standby-ends
        lys-login lock --standby < /dev/null > /tmp/lys-login/lock.out 2> /tmp/lys-login/lock.err
        echo $? > /tmp/lys-login/lock.rc
      fi
      sleep 0.1
    done
  '';

  # The desktop behind the lock is a solid colour of its own, so that the lock
  # screen - which draws the user's own backdrop, a different one - is a frame
  # the eye and a screendump can tell apart from it. Without that the two ends
  # of the lock's dissolve look alike and its fade is invisible (#846).
  desktopColour = "#204060";
  sessionAgentWithBackdrop = pkgs.writeShellScript "lys-login-vm-lock-agent-backdrop" ''
    ${pkgs.swaybg}/bin/swaybg -c '${desktopColour}' &
    exec ${sessionAgent}
  '';

  lockLog = import ../../../../wm/nix/lock-log.nix pkgs.lib;
in {
  name = "lock";
  sessions.${user} = vm.lysWmSession {
    name = "lock";
    agent = sessionAgentWithBackdrop;
    config.input.keyboard = {
      layout = "de,us";
      options = "grp:caps_toggle";
    };
    # Linear, so that every frame of either of the lock's edges is a blend of
    # its two ends at one weight.
    config.animations = {
      enabled = true;
      events.fade_in = {
        curve = "linear";
        duration = 1200;
      };
      events.fade_out = {
        curve = "linear";
        duration = 1200;
      };
    };
  };
  specialisation = "fingerprint";
  module = {
    services.dbus.packages = [fprintdPolicy];
    specialisation.fingerprint.configuration.systemd.services.fake-fprintd = {
      wantedBy = ["multi-user.target"];
      after = ["dbus.service"];
      before = ["lys-login.service"];
      serviceConfig.ExecStart = "${fakeFprintd}";
    };
    users.users.${user} = {
      isNormalUser = true;
      inherit password;
    };
  };
  script = _: ''
    import shlex
    import time
    ${lockLog.python}
    DESKTOP = (0x${builtins.substring 1 2 desktopColour}, 0x${builtins.substring 3 2 desktopColour}, 0x${builtins.substring 5 2 desktopColour})

    def lock_log():
        return machine.succeed("cat /tmp/lys-login/lock.err")

    def await_lock_log(needle, what):
        end = time.monotonic() + 60
        while needle not in lock_log():
            if time.monotonic() >= end:
                machine.screenshot(f"lock-timeout-{what}")
                raise Exception(f"no {what} ({needle!r}) in the lock's log:\n" + lock_log())
            time.sleep(0.5)

    def fprintd():
        return machine.succeed("cat /tmp/lys-login/fprintd.log").split("\n")[:-1]

    def await_fprintd(lines, what):
        end = time.monotonic() + 30
        while fprintd()[-len(lines):] != lines:
            if time.monotonic() >= end:
                raise Exception(f"fprintd did not see {what}: {fprintd()}\n" + lock_log())
            time.sleep(0.3)

    def scan(result):
        machine.succeed(f"busctl call net.reactivated.Fprint /net/reactivated/Fprint/Device/0 dev.stubbe.FakeFprint Scan s {result}")

    def start_lock():
        machine.succeed("rm -f /tmp/lys-login/lock.out /tmp/lys-login/lock.err /tmp/lys-login/lock.rc")
        machine.succeed("touch /tmp/lys-login/lock-now")

    def locked():
        machine.wait_until_succeeds("grep -qx locked /tmp/lys-login/lock.out", timeout=60)
        await_lock_log("lock: session locked", "lock")
        await_fprintd(["claim ${user}", "start any"], "the lock's verification")

    def differing(a, b, step=8):
        """Fraction of a's sampled pixels that b does not repeat."""
        picked = [(x, y) for y in range(0, a.height, step) for x in range(0, a.width, step)]
        return sum(a.pixel(x, y) != b.pixel(x, y) for x, y in picked) / len(picked)

    def blend(frame, before, after, step=8):
        """How far frame is from before to after, and the share of what the edge changes that no single weight explains."""
        changed = []
        for y in range(0, frame.height, step):
            for x in range(0, frame.width, step):
                b, a = before.pixel(x, y), after.pixel(x, y)
                span = tuple(ai - bi for ai, bi in zip(a, b))
                reach = sum(c * c for c in span)
                if reach >= 48 * 48:
                    changed.append((b, span, reach, frame.pixel(x, y)))
        weights = sorted(sum((fi - bi) * si for fi, bi, si in zip(f, b, span)) / reach for b, span, reach, f in changed)
        weight = weights[len(weights) // 2]
        stray = sum(max(abs(fi - (bi + weight * si)) for fi, bi, si in zip(f, b, span)) > 24 for b, span, reach, f in changed)
        return weight, stray / len(changed)

    def since(cursor):
        return f"journalctl --after-cursor={shlex.quote(cursor)} -o cat --no-pager"

    def journal_cursor():
        return machine.succeed("journalctl -q -n 1 --show-cursor -o cat").strip().splitlines()[-1].removeprefix("-- cursor: ")

    def dissolve(what, trigger, settled, fades, cuts, timeout=60):
        """Dump frames across an edge lys-wm says it fades, and insist each is a blend of its two ends that never steps back."""
        slug = "".join(c if c.isalnum() else "-" for c in what)
        before = Screendump(machine, f"lock-{slug}-before")
        cursor = journal_cursor()
        trigger()
        end, frames = time.monotonic() + timeout, []
        while True:
            frame = Screendump(machine, f"lock-{slug}-{len(frames)}")
            frames.append(frame)
            if settled(frame):
                break
            if time.monotonic() >= end:
                raise Exception(f"{what}: the screen never settled, {len(frames)} screendumps after it began")
            time.sleep(0.05)
        machine.wait_until_succeeds(f"{since(cursor)} | grep -qF -e {shlex.quote(fades)} -e {shlex.quote(cuts)}", timeout=30)
        said = machine.succeed(since(cursor)).splitlines()
        cut = [line for line in said if cuts in line]
        if cut:
            raise Exception(f"{what}: lys-wm cut instead of fading:\n" + "\n".join(cut))
        if not any(fades in line for line in said):
            raise Exception(f"{what}: lys-wm did not say {fades!r}")
        after = frames[-1]
        ends = differing(before, after)
        if ends < 0.5:
            raise Exception(f"{what}: the frame before it and the one it settles on differ over only {ends:.0%} of the screen, so no check of the fade between them could mean anything")
        shown = [blend(f, before, after) for f in frames]
        strays = [(i, f"{off:.0%}") for i, (_, off) in enumerate(shown) if off > 0.15]
        if strays:
            raise Exception(f"{what}: screendumps {strays[:8]} are no blend of the frame before it and the one it settles on")
        weights = [round(w, 2) for w, _ in shown]
        back = [i for i in range(1, len(weights)) if weights[i] < weights[i - 1] - 0.05]
        if back:
            raise Exception(f"{what}: screendumps {back[:8]} step back toward the frame before it: {weights}")
        between = sum(1 for w in weights if 0.05 < w < 0.95)
        print(f"{what}: {len(frames)} screendumps, {between} of them between the two frames, the worst {max(off for _, off in shown):.0%} no blend")

    def locked_yet(_):
        return machine.execute("grep -q 'lock: session locked' /tmp/lys-login/lock.err 2>/dev/null")[0] == 0

    def desktop_shown(frame, step=8):
        picked = [(x, y) for y in range(0, frame.height, step) for x in range(0, frame.width, step)]
        return sum(max(abs(c - d) for c, d in zip(frame.pixel(x, y), DESKTOP)) <= 4 for x, y in picked) / len(picked) > 0.98

    def await_desktop():
        end = time.monotonic() + 60
        while not desktop_shown(Screendump(machine, "lock-desktop")):
            if time.monotonic() >= end:
                raise Exception("the desktop's colour never filled the screen before the lock")
            time.sleep(0.2)

    def await_unlocked(what):
        machine.wait_until_succeeds("test -e /tmp/lys-login/lock.rc", timeout=60)
        rc = machine.succeed("cat /tmp/lys-login/lock.rc").strip()
        if rc != "0":
            raise Exception(f"{what}: the lock screen exited {rc}:\n" + lock_log())

    machine.wait_for_unit("fake-fprintd.service")
    machine.wait_until_succeeds("grep -qx ready /tmp/lys-login/fprintd.log", timeout=30)
    machine.wait_for_unit("lys-login.service")
    await_ready(machine, "username", 1)
    machine.send_chars("${user}\n${password}\n")
    machine.wait_until_succeeds("test -e /tmp/lys-login/session-ready", timeout=90)
    machine.wait_until_succeeds("su ${user} -c 'XDG_RUNTIME_DIR=/run/user/$(id -u) busctl --user status org.mpris.MediaPlayer2.fake'", timeout=30)

    await_desktop()
    dissolve("the lock's arrival", start_lock, locked_yet, LOCK_FADES_IN, LOCK_COVERS_AT_ONCE)
    locked()
    machine.screenshot("lock-01-locked")
    await_lock_log('lock: now playing from "org.mpris.MediaPlayer2.fake"', "the player")
    await_lock_log('lock: keyboard layout "German"', "the first layout")

    machine.send_key("caps_lock")
    await_lock_log('lock: keyboard layout "English (US)"', "the switched layout")
    machine.screenshot("lock-02-layout-switched")

    scan("verify-no-match")
    await_lock_log("lock: fingerprint did not match (attempts 1)", "the counted no-match")
    await_fprintd(["scan verify-no-match", "stop", "start any"], "a new scan after the no-match")
    machine.fail("test -e /tmp/lys-login/lock.rc")
    machine.screenshot("lock-03-no-match")

    dissolve("the unlock", lambda: scan("verify-match"), desktop_shown, LOCK_FADES_OUT, LOCK_LEAVES_AT_ONCE)
    await_unlocked("the fingerprint match")
    await_fprintd(["scan verify-match", "stop", "release"], "the match's stop and release")
    if "lock: authentication succeeded" in lock_log():
        raise Exception("the match ran a password conversation:\n" + lock_log())

    dissolve("the second lock", start_lock, locked_yet, LOCK_FADES_IN, LOCK_COVERS_AT_ONCE)
    locked()
    machine.send_chars("${password}\n")
    await_unlocked("the password")
    if "lock: authentication succeeded" not in lock_log():
        raise Exception("the password did not unlock:\n" + lock_log())
    await_fprintd(["stop", "release"], "the password unlock stopping the reader")
    print(lock_log())

    # A standby has everything a lock needs made and locks nothing, and
    # claims no reader, until it is told to; then it is the lock.
    machine.succeed("rm -f /tmp/lys-login/lock.out /tmp/lys-login/lock.err /tmp/lys-login/lock.rc")
    machine.succeed("touch /tmp/lys-login/standby-now")
    machine.wait_until_succeeds("test -e /tmp/lys-login/lock.err", timeout=60)
    await_lock_log("lock: standing by", "the standby")
    seen = fprintd()
    time.sleep(3)
    if "lock: session locked" in lock_log() or machine.succeed("cat /tmp/lys-login/lock.out").strip():
        raise Exception("a standby locked before it was told to:\n" + lock_log())
    if fprintd() != seen:
        raise Exception(f"a standby used the fingerprint reader: {fprintd()[len(seen):]}")
    machine.succeed("echo lock >> /tmp/lys-login/standby.in")
    locked()
    machine.send_chars("${password}\n")
    await_unlocked("the password after a standby's lock")
    print(lock_log())

    # A standby whose shell goes away ends without having locked.
    machine.succeed("rm -f /tmp/lys-login/lock.out /tmp/lys-login/lock.err /tmp/lys-login/lock.rc")
    machine.succeed("touch /tmp/lys-login/standby-ends")
    await_unlocked("the standby nobody asked to lock")
    machine.wait_until_succeeds("test -e /tmp/lys-login/lock.err", timeout=60)
    if "lock: session locked" in lock_log():
        raise Exception("a standby whose stdin ended locked the session:\n" + lock_log())
  '';
}
