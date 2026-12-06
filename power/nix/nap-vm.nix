self: let
  user = "napper";
  uid = 1601;
  unit = "app-nap-1.scope";
  env = "XDG_RUNTIME_DIR=/run/user/${toString uid}";
  nap = "dev.stubbe.lys.Nap1 /dev/stubbe/lys/Nap dev.stubbe.lys.Nap1 SetTimerSlack st ${unit}";
in {
  name = "lys-power writes a woken unit's default timer slack to threads born while it napped";
  module = {
    imports = [self.nixosModules.lys-power];
    services.lys-power.enable = true;
    users.users.${user} = {
      isNormalUser = true;
      inherit uid;
    };
  };
  script = ''
    def as_user(cmd):
        return f"runuser -u ${user} -- env ${env} {cmd}"

    def slack(tid):
        return int(machine.succeed(f"cat /proc/{tid}/timerslack_ns").strip())

    def threads():
        group = machine.succeed(as_user("systemctl --user show -P ControlGroup ${unit}")).strip()
        return machine.succeed(f"cat /sys/fs/cgroup{group}/cgroup.threads").split()

    def owned():
        return [tid for tid in threads() if machine.succeed(f"stat -c %u /proc/{tid}").strip() == "${toString uid}"]

    machine.succeed("systemctl start lys-power.service")
    machine.wait_for_unit("lys-power.service")
    machine.wait_until_succeeds("busctl --system status dev.stubbe.lys.Nap1", timeout=30)
    machine.succeed("systemctl start user@${toString uid}.service")
    machine.wait_for_unit("user@${toString uid}.service")

    machine.succeed("mkfifo -m 666 /tmp/nap-go")
    machine.succeed(as_user("systemd-run --user --scope --unit=${unit} sh -c 'read go < /tmp/nap-go; sleep infinity & wait'") + " >/dev/null 2>&1 &")
    machine.wait_until_succeeds(as_user("systemctl --user is-active ${unit}"), timeout=30)
    machine.wait_until_succeeds(f"[ {len(threads())} -ge 1 ]", timeout=30)
    group = machine.succeed(as_user("systemctl --user show -P ControlGroup ${unit}")).strip()
    root = machine.succeed(f"sleep infinity >/dev/null 2>&1 & echo $! | tee /sys/fs/cgroup{group}/cgroup.procs").strip()

    machine.succeed(as_user("busctl --system call ${nap} 50000000"))
    for tid in owned():
        assert slack(tid) == 50_000_000, f"napped thread {tid} has slack {slack(tid)}"
    assert slack(root) == 50_000, f"a root process in the user's scope took the nap's slack: {slack(root)}"

    machine.succeed("echo go > /tmp/nap-go")
    machine.wait_until_succeeds(f"[ {len(owned())} -ge 2 ]", timeout=30)
    born = [tid for tid in owned() if slack(tid) == 50_000_000]
    assert len(born) == len(owned()), f"threads {owned()} born while napped have slack {[slack(t) for t in owned()]}"

    refusal = machine.fail(as_user("busctl --system call ${nap} 0 2>&1"))
    assert "more than 0" in refusal, refusal
    machine.succeed(as_user("busctl --system call ${nap} 50000"))
    woken = {tid: slack(tid) for tid in threads()}
    assert all(s == 50_000 for s in woken.values()), f"after waking, the unit's threads have slack {woken}, want 50000 each"

    machine.succeed(f"kill {root}")
    machine.succeed(as_user("systemctl --user stop ${unit}"))
  '';
}
