{
  pkgs,
  lib,
  self,
  vm,
  ...
}: let
  user = "uma";
  password = "lys-login-vm";
  otherRuntimeDir = "/run/lys-login-elsewhere";
  first = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-login;
  next = first.overrideAttrs (old: {version = "${old.version}-next";});

  refusing = pkgs.writeShellScriptBin "lys-login-daemon" ''
    echo "this build cannot take over: $*" >&2
    exit 3
  '';
  failsToResume = pkgs.writeShellScriptBin "lys-login-daemon" ''
    if [ "$1" = daemon-resume ] && [ "$2" != --check ]; then
      state=$3
      shift 4
      exec ${next}/bin/lys-login-daemon daemon-resume --state-fd "$state" -- --runtime-dir ${otherRuntimeDir} "$@"
    fi
    exec ${next}/bin/lys-login-daemon "$@"
  '';

  requestUpgrade =
    pkgs.writers.writePython3 "lys-login-vm-request-upgrade" {} ''
      import json
      import socket
      import sys

      conn = socket.socket(socket.AF_UNIX)
      conn.settimeout(60)
      conn.connect("/run/lys-login/upgrade.sock")
      request = {"exec": sys.argv[1], "args": sys.argv[2:]}
      conn.sendall(json.dumps(request).encode())
      conn.shutdown(socket.SHUT_WR)
      print(json.load(conn.makefile()))
    '';

  agent = pkgs.writeShellScript "lys-login-vm-upgrade-agent" ''
    rm -f /tmp/lys-login/end-session
    env > /tmp/lys-login/session-env.tmp
    mv /tmp/lys-login/session-env.tmp /tmp/lys-login/session-env
    until [ -e /tmp/lys-login/end-session ]; do
      if [ -e /tmp/lys-login/lock-now ]; then
        rm -f /tmp/lys-login/lock-now
        lys-login lock > /tmp/lys-login/lock.out 2> /tmp/lys-login/lock.err
        echo $? > /tmp/lys-login/lock.rc
      fi
      sleep 0.1
    done
  '';

  formerRuntime = pkgs.writeText "lys-login-vm-upgrade-former-runtime.yaml" ''
    login:
      background-mode: image
      background-image: /etc/lys-shell/greeter-background.png
    styling:
      theme: kept-across-the-move
  '';
  formerBackground = pkgs.runCommand "lys-login-vm-upgrade-former-background.png" {} "printf 'former background' > $out";

  staged = pkgs.writeText "lys-login-vm-upgrade-staged.yaml" ''
    login:
      background-mode: color
      background-color: "#ff0000"
  '';
in {
  name = "upgrade";
  sessions.${user} = vm.lysWmSession {
    name = "upgrade";
    inherit agent;
  };
  module = {
    programs.lys-login.package = first;
    specialisation = {
      refusing.configuration.programs.lys-login.package = lib.mkForce refusing;
      next.configuration.programs.lys-login = {
        package = lib.mkForce next;
        greeter.session.environment = ["LYS_UPGRADE_VM=next"];
      };
    };
    users.users.${user} = {
      isNormalUser = true;
      inherit password;
    };
  };
  script = nodes: ''
    import shlex
    import time
    from datetime import timedelta

    UPGRADE_TO_FIRST = "${nodes.machine.systemd.services.lys-login.serviceConfig.ExecReload}"
    FIRST = "${first}"
    NEXT = "${next}"
    SWITCH = "/run/booted-system/specialisation/{}/bin/switch-to-configuration test"

    def daemon():
        return int(machine.succeed("systemctl show -P MainPID lys-login.service"))

    def exe(pid):
        return machine.succeed(f"readlink /proc/{pid}/exe").strip()

    def runs(pid, build, what):
        got = exe(pid)
        if not got.startswith(build + "/"):
            raise Exception(f"{what} (pid {pid}) runs {got}, want {build}")

    def worker():
        return int(machine.succeed("pgrep -f '^/nix/store/[^ ]*/lys-login-daemon worker session' | head -n 1").strip())

    def locker():
        return int(machine.succeed("pgrep -u ${user} -f 'lys-login lock$' | head -n 1").strip())

    def greeter():
        return int(machine.succeed("pgrep -u lys-greeter -f 'lys-login greet' | head -n 1").strip())

    def alive(pid, what):
        state = machine.succeed(f"ps -o stat= -p {pid}").strip()
        if state.startswith("Z"):
            raise Exception(f"{what} (pid {pid}) is a zombie")

    def journal():
        return machine.succeed("scenario-journal -b -u lys-login -o cat --no-pager")

    def as_user(command):
        return (
            "su ${user} -s /bin/sh -c "
            + shlex.quote(f"DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/{UID}/bus XDG_RUNTIME_DIR=/run/user/{UID} {command}")
        )

    def tracked(through):
        cursor = "XCURSOR_THEME=vm XCURSOR_SIZE=32"
        machine.succeed(as_user(f"{cursor} {through}/bin/lys-login record-cursor"))
        code, out = machine.execute(f"su lys-greeter -s /bin/sh -c '{cursor} {through}/bin/lys-login record-cursor' 2>&1")
        if code == 0:
            raise Exception(f"another account recorded a cursor: {out}")

    def session_up(sid, compositor, session_worker):
        state = machine.succeed(f"loginctl show-session {sid} -P State").strip()
        if state not in ("active", "online"):
            raise Exception(f"logind's session {sid} is {state}")
        alive(compositor, "the session's compositor")
        alive(session_worker, "the session's worker")

    def collection_locked():
        return machine.execute(as_user("busctl --user get-property org.freedesktop.secrets /org/freedesktop/secrets/collection/login org.freedesktop.Secret.Collection Locked"))[1].strip()

    def await_collection(state, timeout):
        machine.wait_until_succeeds(as_user(f"busctl --user get-property org.freedesktop.secrets /org/freedesktop/secrets/collection/login org.freedesktop.Secret.Collection Locked | grep -qx 'b {state}'"), timeout=timeout)

    def lock_collection():
        machine.succeed(as_user("busctl --user call org.freedesktop.secrets /org/freedesktop/secrets org.freedesktop.Secret.Service Lock ao 1 /org/freedesktop/secrets/collection/login"))
        await_collection("true", 10)

    def lock():
        machine.succeed("rm -f /tmp/lys-login/lock.out /tmp/lys-login/lock.err /tmp/lys-login/lock.rc")
        machine.succeed("touch /tmp/lys-login/lock-now")
        machine.wait_until_succeeds("grep -qx locked /tmp/lys-login/lock.out", timeout=60)
        machine.wait_until_succeeds("grep -q 'lock: session locked' /tmp/lys-login/lock.err", timeout=10)
        return locker()

    def locked_hint(sid):
        return machine.succeed(f"loginctl show-session {sid} -P LockedHint").strip()

    def unlock(sid):
        end = time.monotonic() + 60
        while machine.execute("test -e /tmp/lys-login/lock.rc")[0] != 0:
            if time.monotonic() >= end:
                raise Exception("the lock screen did not unlock:\n" + machine.succeed("cat /tmp/lys-login/lock.err"))
            machine.send_chars("${password}\n")
            time.sleep(2)
        rc = machine.succeed("cat /tmp/lys-login/lock.rc").strip()
        if rc != "0":
            raise Exception(f"the lock screen exited {rc}:\n" + machine.succeed("cat /tmp/lys-login/lock.err"))
        if locked_hint(sid) != "no":
            raise Exception("logind still has the session locked after the unlock")

    def console_shown_while(done, what):
        end = time.monotonic() + 60
        shot = None
        while not done():
            if time.monotonic() >= end:
                raise Exception(f"{what} did not finish")
            shot = Screendump(machine, "console-probe")
            body = shot.pixels
            text = sum(1 for at in range(0, len(body) - 3, 21) if body[at:at + 3] == b"\xaa\xaa\xaa")
            if text > 1000:
                machine.screenshot("upgrade-console-shown")
                raise Exception(f"the kernel's console shows during {what}: {text} sampled pixels of its text")
        if shot is not None:
            os.remove(shot.path)

    def session_env_written():
        return machine.execute("test -s /tmp/lys-login/session-env")[0] == 0

    def login(field, occurrence, typed, build):
        await_ready(machine, field, occurrence)
        machine.succeed("rm -f /tmp/lys-login/session-env")
        machine.send_chars(typed + "\n")
        console_shown_while(session_env_written, "the login")
        machine.wait_until_succeeds("test -s /tmp/lys-login/session-env", timeout=60)
        session_worker = worker()
        runs(session_worker, build, "the session's worker")
        env = dict(l.split("=", 1) for l in machine.succeed("cat /tmp/lys-login/session-env").splitlines() if "=" in l)
        compositor = int(machine.succeed(f"pgrep -P {session_worker}").strip())
        return env["XDG_SESSION_ID"], compositor, session_worker

    def logout(sid, compositor, session_worker):
        machine.succeed("touch /tmp/lys-login/end-session")
        machine.succeed(f"kill -TERM {compositor}")
        console_shown_while(lambda: machine.execute("pgrep -u lys-greeter -f 'lys-login greet'")[0] == 0, "the logout")
        machine.wait_until_succeeds(f"! test -e /proc/{session_worker}", timeout=30)
        machine.wait_until_succeeds(f"! loginctl show-session {sid}", timeout=30)
        machine.wait_until_succeeds("pgrep -u lys-greeter -f 'lys-login greet'", timeout=60)

    machine.wait_for_unit("lys-login.service")
    machine.wait_until_succeeds("pgrep -u lys-greeter -f 'lys-login greet'", timeout=90)
    UID = machine.succeed("id -u ${user}").strip()
    pid = daemon()
    runs(pid, FIRST, "the daemon")
    sid, compositor, session_worker = login("username", 1, "${user}\n${password}", FIRST)
    runs(session_worker, FIRST, "the session's worker")
    await_collection("false", 40)
    machine.screenshot("upgrade-01-session")
    tracked(FIRST)
    args = machine.succeed(f"cat /proc/{pid}/cmdline").split("\0")[2:-1]
    out = machine.succeed(
        "${requestUpgrade} ${failsToResume}/bin/lys-login-daemon "
        + " ".join(shlex.quote(a) for a in args)
    )
    if "could not resume" not in out or "${otherRuntimeDir}" not in out:
        raise Exception(f"the failed resume answered {out}")
    if daemon() != pid:
        raise Exception("the failed resume changed the daemon's pid")
    runs(pid, FIRST, "the rolled-back daemon")
    if "dm: rolled back to" not in journal():
        raise Exception("the rollback is not in the journal")
    session_up(sid, compositor, session_worker)
    tracked(FIRST)
    lock_collection()
    old_locker = lock()
    runs(old_locker, FIRST, "the lock screen")
    if locked_hint(sid) != "yes":
        raise Exception("logind does not have the session locked")
    machine.screenshot("upgrade-02-locked")
    machine.wait_until_fails("systemctl is-active --quiet user@$(id -u lys-greeter).service", timeout=timedelta(seconds=60))
    code, out = machine.execute(SWITCH.format("refusing") + " 2>&1")
    print(out)
    if code == 0:
        raise Exception("the switch to a refusing build succeeded")
    if "this build cannot take over" not in out or "lys-login-upgrade-failed" not in out:
        raise Exception("the switch does not say why the upgrade failed:\n" + out)
    if "this build cannot take over" not in journal():
        raise Exception("the refusal's reason is not in the unit's journal:\n" + journal()[-3000:])
    if daemon() != pid:
        raise Exception("the refused upgrade changed the daemon's pid")
    runs(pid, FIRST, "the daemon after the refused upgrade")
    if machine.succeed("systemctl is-active lys-login.service").strip() != "active":
        raise Exception("the refused upgrade took the unit down")
    session_up(sid, compositor, session_worker)
    tracked(FIRST)
    alive(old_locker, "the lock screen")
    machine.succeed(
        "install -D -m 0644 ${formerRuntime} /etc/lys-shell/runtime.yaml",
        "install -D -m 0644 ${formerBackground} /etc/lys-shell/greeter-background.png",
    )
    machine.succeed(SWITCH.format("next") + " 2>&1")
    if daemon() != pid:
        raise Exception("the upgrade changed the daemon's pid")
    runs(pid, NEXT, "the upgraded daemon")
    if "dm: upgraded in place from" not in journal():
        raise Exception("the upgrade is not in the journal:\n" + journal()[-3000:])
    session_up(sid, compositor, session_worker)
    runs(session_worker, FIRST, "the session's worker, which holds its PAM handle")
    tracked(NEXT)
    if "dm: moved the login screen's changes from beside /etc/lys-shell/config.yaml to /var/lib/lys-login/greeter/runtime.yaml" not in journal():
        raise Exception("the upgrade did not say it moved the login screen's changes:\n" + journal()[-3000:])
    machine.fail("test -e /etc/lys-shell/runtime.yaml")
    machine.fail("test -e /etc/lys-shell/greeter-background.png")
    moved = machine.succeed("su lys-greeter -s /bin/sh -c 'cat /var/lib/lys-login/greeter/runtime.yaml'")
    if "kept-across-the-move" not in moved or "/var/lib/lys-login/greeter/greeter-background.png" not in moved:
        raise Exception(f"the moved changes read:\n{moved}")
    if machine.succeed("su lys-greeter -s /bin/sh -c 'cat /var/lib/lys-login/greeter/greeter-background.png'") != "former background":
        raise Exception("the background did not move with the changes")
    machine.succeed(as_user("lys-login apply-config ${staged}"))
    applied = machine.succeed("cat /var/lib/lys-login/greeter/runtime.yaml")
    if "ff0000" not in applied or "kept-across-the-move" not in applied:
        raise Exception(f"apply-config after the move left:\n{applied}")
    alive(old_locker, "the lock screen")
    runs(old_locker, FIRST, "the lock screen")
    if locked_hint(sid) != "yes":
        raise Exception("the upgrade dropped the lock")
    machine.fail("test -e /tmp/lys-login/lock.rc")
    machine.screenshot("upgrade-03-still-locked")
    if collection_locked() != "b true":
        raise Exception("the collection unlocked before the unlock")
    unlock(sid)
    await_collection("false", 20)
    lock_collection()
    new_locker = lock()
    runs(new_locker, NEXT, "the next lock screen")
    unlock(sid)
    await_collection("false", 20)
    session_up(sid, compositor, session_worker)
    logout(sid, compositor, session_worker)
    next_greeter = greeter()
    runs(next_greeter, NEXT, "the next greeter")
    if "LYS_UPGRADE_VM=next" not in machine.succeed(f"tr '\\0' ' ' < /proc/{next_greeter}/cmdline"):
        raise Exception("the next greeter runs without the new configuration's arguments")
    await_ready(machine, "password", 1)
    machine.screenshot("upgrade-04-next-greeter")
    if daemon() != pid:
        raise Exception("logging out changed the daemon's pid")
    went_ahead = journal().count("dm: an upgrade at the greeter goes ahead: no login is under way")
    machine.succeed(UPGRADE_TO_FIRST)
    machine.wait_until_succeeds(f"[ \"$(scenario-journal -b -u lys-login -o cat --no-pager | grep -c 'dm: an upgrade at the greeter goes ahead: no login is under way')\" -gt {went_ahead} ]", timeout=30)
    runs(pid, FIRST, "the daemon upgraded at the greeter")
    machine.wait_until_succeeds(f"! test -e /proc/{next_greeter}", timeout=30)
    machine.wait_until_succeeds("pgrep -u lys-greeter -f 'lys-login greet'", timeout=60)
    runs(greeter(), FIRST, "the greeter after the upgrade at the greeter")
    sid, compositor, session_worker = login("password", 2, "${password}", FIRST)
    tracked(FIRST)
    logout(sid, compositor, session_worker)

    sid, compositor, session_worker = login("password", 3, "${password}", FIRST)
    machine.succeed("touch /tmp/lys-login/end-session")
    begun = time.monotonic()
    machine.succeed("systemctl stop lys-login.service")
    took = time.monotonic() - begun
    if took >= 20:
        raise Exception(f"stopping with a session running took {took:.0f}s")
    machine.wait_until_succeeds(f"! test -e /proc/{session_worker}", timeout=10)
    machine.wait_until_succeeds(f"! loginctl show-session {sid}", timeout=30)
    if "dm: stopping: ending the session of" not in journal():
        raise Exception("the daemon did not say it ended the session")
    if "timed out" in machine.succeed("scenario-journal -b -u lys-login.service --no-pager"):
        raise Exception("the stop waited out a timeout")
    machine.succeed("systemctl start lys-login.service")
    machine.wait_until_succeeds("pgrep -u lys-greeter -f 'lys-login greet'", timeout=60)

    sid, compositor, session_worker = login("password", 4, "${password}", NEXT)
    crashed = daemon()
    machine.succeed("systemctl kill -s KILL --kill-whom=main lys-login.service")
    machine.wait_until_succeeds(f"[ \"$(systemctl show -P MainPID lys-login.service)\" != {crashed} ] && [ \"$(systemctl show -P MainPID lys-login.service)\" != 0 ]", timeout=30)
    machine.wait_until_succeeds("scenario-journal -b -u lys-login -o cat --no-pager | grep -q 'the greeter waits for them to end'", timeout=30)
    alive(session_worker, "the session's worker after the crash")
    if machine.execute("pgrep -u lys-greeter -f 'lys-login greet'")[0] == 0:
        raise Exception("a greeter started on top of the live session")
    logout(sid, compositor, session_worker)

    sid, compositor, session_worker = login("password", 5, "${password}", NEXT)
    waits = journal().count("the greeter waits for them to end")
    machine.succeed("systemctl kill -s KILL --kill-whom=main lys-login.service")
    machine.wait_until_succeeds(f"[ \"$(scenario-journal -b -u lys-login -o cat --no-pager | grep -c 'the greeter waits for them to end')\" -gt {waits} ]", timeout=30)
    machine.succeed("touch /tmp/lys-login/end-session")
    machine.succeed("systemctl stop lys-login.service")
    machine.wait_until_succeeds(f"! test -e /proc/{session_worker}", timeout=20)
    machine.wait_until_succeeds(f"! loginctl show-session {sid}", timeout=30)
    machine.succeed("systemctl start lys-login.service")
    machine.wait_until_succeeds("pgrep -u lys-greeter -f 'lys-login greet'", timeout=60)

    log = journal()
    for absent in ("dm: greeter: the greeter ended", "dm: greeter connection:", "dm: an upgrade waits for the logins under way", "panic"):
        if absent in log:
            raise Exception(f"the journal has {absent!r}:\n" + log[-4000:])
  '';
}
