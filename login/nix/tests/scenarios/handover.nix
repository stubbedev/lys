{
  pkgs,
  vm,
  ...
}: let
  user = "hugo";
  password = "lys-handover-vm";
  greeterColour = "2a4a3a";
  sessionColour = "3050a0";

  greeterBackground = pkgs.writeText "lys-login-vm-handover-runtime.yaml" ''
    login:
      background-mode: color
      background-color: "#${greeterColour}"
  '';

  session = vm.lysWmSession {
    name = "handover";
    agent = "${pkgs.swaybg}/bin/swaybg -c '#${sessionColour}'";
    config.animations = {
      enabled = true;
      events.fade_in = {
        curve = "linear";
        duration = 1500;
      };
    };
  };

  handoverLog = import ../../../../wm/nix/handover-log.nix pkgs.lib;

  rgb = hex: "(0x${builtins.substring 0 2 hex}, 0x${builtins.substring 2 2 hex}, 0x${builtins.substring 4 2 hex})";
in {
  name = "handover";
  sessions.${user} = session;
  module = {
    users.users.${user} = {
      isNormalUser = true;
      inherit password;
    };
  };
  script = _: ''
    import json
    import shlex
    import time
    ${handoverLog.python}
    GREETER = ${rgb greeterColour}
    SESSION = ${rgb sessionColour}
    SEGMENT = tuple(s - g for s, g in zip(SESSION, GREETER))

    def background(shot):
        return shot.pixel(shot.width // 10, shot.height // 2)

    def along(colour):
        t = sum((c - g) * d for c, g, d in zip(colour, GREETER, SEGMENT)) / sum(d * d for d in SEGMENT)
        return t, max(abs(c - (g + t * d)) for c, g, d in zip(colour, GREETER, SEGMENT))

    def dark(shot):
        samples = [shot.pixel(x, y) for y in range(0, shot.height, 16) for x in range(0, shot.width, 16)]
        return sum(max(p) < 16 for p in samples) / len(samples)

    def keep(shot, what):
        kept = os.path.join(machine.out_dir, f"handover-{what}.ppm")
        os.replace(shot.path, kept)
        return kept

    def journal():
        return machine.succeed("scenario-journal -u lys-login -o cat --no-pager")

    machine.wait_for_unit("lys-login.service")
    await_ready(machine, "username", 1)
    machine.succeed("install -D -m 0644 ${greeterBackground} /var/lib/lys-login/greeter/runtime.yaml")
    machine.succeed("systemctl restart lys-login.service")
    await_ready(machine, "username", 2)
    end = time.monotonic() + 30
    while background(Screendump(machine, "handover")) != GREETER:
        if time.monotonic() >= end:
            machine.screenshot("handover-timeout-greeter")
            raise Exception(f"the greeter does not show its background {GREETER} 30s after it was ready")
        time.sleep(0.5)
    machine.screenshot("handover-01-greeter")

    login = machine.succeed("journalctl -q -n 1 --show-cursor -o cat").strip().splitlines()[-1].removeprefix("-- cursor: ")
    machine.send_chars("${user}\n${password}")
    machine.send_key("ret")
    shown = []
    end = time.monotonic() + 120
    while True:
        shot = Screendump(machine, "handover")
        colour, black = background(shot), dark(shot)
        t, off = along(colour)
        if black >= 0.99:
            raise Exception(f"screendump {len(shown)} after the login is black, {black:.1%} of it dark; kept as {keep(shot, 'black')}")
        if off > 8 or not -0.02 <= t <= 1.02:
            raise Exception(f"screendump {len(shown)} after the login shows {colour}, {black:.1%} of it dark: neither the greeter's {GREETER}, the session's {SESSION} nor a blend of them; kept as {keep(shot, 'foreign')}")
        shown.append(t)
        if t >= 0.98 and off <= 3:
            break
        if time.monotonic() >= end:
            raise Exception(f"the session's frame did not show within 120s of the login: {len(shown)} screendumps, the last {t:.2f} of the way from the greeter's")
    os.remove(shot.path)
    machine.screenshot("handover-02-session")

    if shown[0] > 0.02:
        raise Exception(f"the first screendump after the login is {shown[0]:.2f} of the way to the session's frame, not the greeter's")
    back = [i for i in range(1, len(shown)) if shown[i] < shown[i - 1] - 0.02]
    if back:
        raise Exception(f"screendumps {back[:8]} step back toward the greeter's frame: {shown}")

    machine.wait_until_succeeds("scenario-journal -u lys-login -o cat --no-pager | grep -q 'dm: bound the framebuffer console .* again: a compositor replaced the greeter.s last frame'", timeout=30)
    log = journal()
    for want in ("greeter: the session dissolves in over the greeter's frame on 1 outputs", "dm: unbound the framebuffer console", "dm: the compositor of the greeter stopped"):
        if want not in log:
            raise Exception(f"the journal lacks {want!r}:\n" + log[-4000:])
    # The first login of this boot had the console's takeover deferred. The
    # kernel stamps its lines when it writes them, the journal the daemon's when
    # it reads them, so a takeover before the daemon's line came before it.
    # The lines are picked in the machine: of an answer of the whole boot's, now
    # and then a piece is lost on the way to the test driver.
    DEFERRED, TAKEN, READY, STOPS = "fbcon: Deferring console take-over", "fbcon: Taking over console", "greeter: ready", "dm: stop the greeter: "
    picked = " ".join(f"-e {shlex.quote(text)}" for text in (DEFERRED, TAKEN, READY, STOPS))
    boot = [json.loads(line) for line in machine.succeed(f"journalctl -b -o json --no-pager -t kernel -t lys-login | grep -F {picked}").splitlines()]
    def times(text):
        return [int(e.get("_SOURCE_MONOTONIC_TIMESTAMP", e["__MONOTONIC_TIMESTAMP"])) for e in boot if text in e["MESSAGE"]]
    deferred, takeovers, ready, stops = map(times, (DEFERRED, TAKEN, READY, STOPS))
    if not deferred or not ready or not stops:
        raise Exception(f"the boot has no deferred takeover ({deferred}), no greeter ({ready}) or no login ({stops})")
    if len(takeovers) != 1 or not min(ready) < takeovers[0] < min(stops):
        raise Exception(f"the framebuffer console took over at {takeovers} us, want once, after the first greeter was ready at {min(ready)} and before the login stopped it at {min(stops)}")

    since_login = f"journalctl --after-cursor={shlex.quote(login)} -o cat --no-pager"
    machine.wait_until_succeeds(f"{since_login} | grep -qF -e {shlex.quote(HANDOVER_FADES)} -e {shlex.quote(HANDOVER_CUTS)}", timeout=30)
    said = machine.succeed(since_login).splitlines()
    cuts = [line for line in said if HANDOVER_CUTS in line]
    if cuts:
        raise Exception("the session's lys-wm cut from the greeter's frame instead of fading from it:\n" + "\n".join(cuts))
    if not any(HANDOVER_FADES in line for line in said):
        raise Exception(f"the session's lys-wm did not say it {HANDOVER_FADES}")
    between = sum(1 for t in shown if 0.05 < t < 0.95)
    print(f"the login: {len(shown)} screendumps from the greeter's frame to the session's, {between} of them between the two")
  '';
}
