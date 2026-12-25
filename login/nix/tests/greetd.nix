{
  pkgs,
  self,
  vm,
  ...
}: let
  lysWm = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-wm;
  password = "lys-login-vm";
  journald = ["${pkgs.systemd}/bin/systemd-cat" "--identifier=lys-greeter"];

  # An erased root: the login screen's state starts empty at every boot, and
  # only the directories programs.lys.persistence lists come back, bound from
  # /persist, the way impermanence restores them. A VM test's `fileSystems` are
  # virtualisation's: the tmpfs goes in virtualisation.fileSystems, which is
  # what the machine mounts.
  erasedRoot = {
    config,
    lib,
    ...
  }: let
    entries = builtins.filter (e: lib.hasPrefix "/var/lib/" e.directory) config.programs.lys.persistence;
  in {
    virtualisation.fileSystems."/var/lib/lys-login" = {
      device = "tmpfs";
      fsType = "tmpfs";
      neededForBoot = true;
      options = ["mode=0755"];
    };
    systemd.tmpfiles.rules = ["d /persist 0755 root root -"];
    systemd.services.lys-login-vm-persist = {
      description = "put the login screen's persisted state back on the erased root";
      wantedBy = ["multi-user.target"];
      # The changes the root oneshot moves into the greeter's state directory
      # have to land in it once it is the persisted one, not before.
      before = ["greetd.service" "lys-login-migrate-greeter.service"];
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
      };
      script =
        lib.concatMapStrings (e: ''
          mkdir -p "/persist${e.directory}" "${e.directory}"
          ${pkgs.util-linux}/bin/mount --bind "/persist${e.directory}" "${e.directory}"
          chown ${e.user}:${e.group} "${e.directory}"
          chmod ${e.mode} "${e.directory}"
        '')
        entries;
    };
  };

  session = pkgs.writeShellScript "lys-login-vm-greetd-session" ''
    id -un > /tmp/lys-login/session
    sleep 2
  '';

  wallclockTest = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-login.overrideAttrs {
    pname = "lys-login-wallclock-test";
    goTests = ["lib/wallclock"];
    postInstall = "";
    postFixup = "";
    buildPhase = ''
      runHook preBuild
      go test -c -o wallclock.test ./lib/wallclock
      runHook postBuild
    '';
    doCheck = false;
    installPhase = ''
      runHook preInstall
      install -Dm755 wallclock.test $out/bin/wallclock.test
      runHook postInstall
    '';
  };

  # Only the running machine's own boot: a cursor in /run does not survive the
  # power cycle the persist scenario does, so a query that falls back to the
  # whole journal would read the previous boot's shutdown, where greetd logs
  # 'greeter exited without creating a session' for the greeter it ends, as a
  # restart. The boot scope cannot be lost that way and covers this boot from
  # its first entry, so nothing early can slip past it either.
  helpers = ''
    def logs_of(machine):
        return machine.succeed("scenario-journal -b -u greetd -t lys-greeter -o cat --no-pager")

    def no_xkb_errors(machine):
        logged = machine.succeed("scenario-journal -t lys-greeter -o cat --no-pager | grep 'XKB-' || true")
        if logged:
            raise Exception(f"the greeter on {machine.name} lacks keyboard or locale data:\n{logged}")

    def greeter_never_failed(machine):
        failed = machine.succeed("scenario-journal -b -u greetd -o cat --no-pager | grep 'greeter exited without creating a session' || true")
        if failed:
            raise Exception(f"greetd started its greeter again on {machine.name}:\n" + logs_of(machine))

    def login_through(machine, scenario, user):
        machine.wait_for_unit("greetd.service")
        await_ready(machine, "username", 1)
        machine.screenshot(f"{scenario}-01-greeter")

        machine.send_chars(f"{user}\nwrong-password\n")
        machine.wait_until_succeeds("scenario-journal -t lys-greeter -o cat --no-pager | grep -q 'greeter: authentication failed'", timeout=30)
        machine.screenshot(f"{scenario}-02-wrong-password")
        machine.fail("test -e /tmp/lys-login/session")

        machine.send_chars("${password}\n")
        machine.wait_until_succeeds("test -s /tmp/lys-login/session", timeout=60)
        seen = machine.succeed("cat /tmp/lys-login/session").strip()
        if seen != user:
            raise Exception(f"the session ran as {seen}:\n" + logs_of(machine))

        await_ready(machine, "password", 1)
        machine.screenshot(f"{scenario}-03-greeter-again")
  '';

  user = name: {
    users.users.${name} = {
      isNormalUser = true;
      inherit password;
    };
  };

  applyAction = "dev.stubbe.lys.login.apply-config";

  # The scripted interfaces of a VM test go down whenever they like at
  # shutdown: this address goes with network.target, as NetworkManager's and
  # networkd's do.
  networkAddress = "10.99.0.1/32";
  # A remote session that takes its time to end, and then says whether the
  # machine still had that address.
  lastWord = "/var/lib/lys-login-vm-last-word";
  remoteSession = pkgs.writeShellScript "lys-login-vm-remote-session" ''
    trap "" TERM HUP
    touch /tmp/lys-login/remote
    until [ "$(systemctl is-system-running)" = stopping ]; do sleep 0.1; done
    sleep 3
    ip -4 -o addr show dev lo > ${lastWord}
    sync
  '';

  scenarios = [
    {
      name = "migrate";
      module = {};
      script = _: ''
        machine.wait_for_unit("greetd.service")
        machine.succeed("systemctl is-active --quiet lys-login-migrate-greeter.service")

        # /etc is generated on NixOS: plant the file the way the upgrade
        # scenario does, which makes the directory it goes in too.
        machine.succeed("printf 'styling:\\n  theme: kept\\n' > /tmp/lys-login/former.yaml")
        machine.succeed("install -D -m 0644 /tmp/lys-login/former.yaml /etc/lys-shell/runtime.yaml")
        machine.succeed("systemctl restart lys-login-migrate-greeter.service")
        moved = machine.succeed("cat /var/lib/lys-login/greeter/runtime.yaml")
        if "theme: kept" not in moved:
            raise Exception(f"the oneshot did not move the login screen's changes: {moved}")
        machine.fail("test -e /etc/lys-shell/runtime.yaml")

        machine.succeed("systemctl restart lys-login-migrate-greeter.service")
        again = machine.succeed("cat /var/lib/lys-login/greeter/runtime.yaml")
        if again != moved:
            raise Exception(f"a second run changed the login screen's changes:\n{again}")

        refused = machine.fail("su -s /bin/sh spare -c 'lys-login migrate-greeter' 2>&1")
        if "only root" not in refused:
            raise Exception(f"a user ran migrate-greeter: {refused}")
        greeter_never_failed(machine)
      '';
    }
    {
      name = "lavapipe";
      module = user "pia";
      script = _: ''
        login_through(machine, "lavapipe", "pia")
        no_xkb_errors(machine)
        greeter_never_failed(machine)
        kiosk = machine.succeed("for p in $(pgrep -u greeter); do printf '%s %s\\n' $p $(readlink /proc/$p/exe); done").splitlines()
        lys_wm = [fields[0] for fields in map(str.split, kiosk) if len(fields) == 2 and fields[1].startswith("${lysWm}/")]
        if not lys_wm:
            raise Exception(f"the greeter does not run in lys-wm: {kiosk}")
        env = machine.succeed(f"tr '\\0' '\\n' < /proc/{lys_wm[0]}/environ").split()
        if "LYS_WM_RENDERER=lavapipe" not in env:
            raise Exception(f"greetd's lys-wm does not render on lavapipe: {env}")
      '';
    }
    {
      name = "hidden";
      module = user "hugo";
      script = _: ''
        machine.wait_for_unit("greetd.service")
        await_ready(machine, "username", 1)
        logged = machine.succeed("scenario-journal -t lys-greeter -o cat --no-pager")
        lists = [line.rsplit("login users:", 1)[1].split() for line in logged.splitlines() if "greeter: listing " in line and "login users:" in line]
        if not lists:
            raise Exception(f"the greeter did not say whom it lists:\n{logged}")
        if "spare" in lists[-1]:
            raise Exception(f"the account above login.defs' UID_MAX was listed: {lists[-1]}")
        if "hugo" not in lists[-1]:
            raise Exception(f"the regular account was left out: {lists[-1]}")
        greeter_never_failed(machine)
        machine.screenshot("hidden-01-list")
        machine.send_chars("spare\nspare-vm\n")
        machine.wait_until_succeeds("test -s /tmp/lys-login/session", timeout=30)
        seen = machine.succeed("cat /tmp/lys-login/session").strip()
        if seen != "spare":
            raise Exception(f"typing the hidden account's name ran the session as {seen}")
      '';
    }
    {
      name = "deadkey";
      specialisation = "deadkey";
      module.imports = [
        (user "dora")
        {
          specialisation.deadkey.configuration.services.xserver.xkb = {
            layout = "us";
            variant = "intl";
          };
        }
      ];
      script = _: ''
        machine.wait_for_unit("greetd.service")
        machine.succeed("printf 'dora:caf\\303\\251\\n' | chpasswd")
        await_ready(machine, "username", 1)
        machine.send_chars("dora\ncaf'e\n")
        machine.wait_until_succeeds("test -s /tmp/lys-login/session", timeout=30)
        no_xkb_errors(machine)
        greeter_never_failed(machine)
      '';
    }
    {
      name = "wallclock";
      module = {};
      script = _: ''
        machine.succeed(
            "cd /tmp && LYS_WALLCLOCK_VM=1 ${wallclockTest}/bin/wallclock.test "
            + "-test.v -test.count=1 -test.run '^TestSettingTheClockWakesTheTimer$' >&2"
        )
      '';
    }
    {
      name = "persist";
      module.imports = [
        (user "paula")
        {
          # What lys-settings asks polkit for when it applies a login screen
          # change under greetd, answered without a prompt: no agent runs here.
          security.polkit.extraConfig = ''
            polkit.addRule(function(action, subject) {
              if (action.id == "${applyAction}" && subject.user == "paula") {
                return polkit.Result.YES;
              }
            });
          '';
          services.openssh.enable = true;
          systemd.services.lys-login-vm-network = {
            wantedBy = ["multi-user.target"];
            before = ["network.target"];
            serviceConfig = {
              Type = "oneshot";
              RemainAfterExit = true;
              ExecStart = "${pkgs.iproute2}/bin/ip addr add ${networkAddress} dev lo";
              ExecStop = "${pkgs.iproute2}/bin/ip addr del ${networkAddress} dev lo";
            };
          };
        }
      ];
      script = _: ''
        import time

        def background():
            shot = Screendump(machine, "persist")
            return shot.pixel(shot.width // 10, shot.height // 2)

        def await_red(what, deadline=30.0, step=0.5):
            end = time.monotonic() + deadline
            seen = background()
            while not (seen[0] > 200 and seen[1] < 60 and seen[2] < 60):
                if time.monotonic() >= end:
                    machine.screenshot(f"timeout-{what}")
                    raise Exception(f"the {what} shows {seen} after {deadline}s, want the red the change names")
                time.sleep(step)
                seen = background()

        machine.wait_for_unit("greetd.service")
        machine.succeed("echo sentinel > /var/lib/lys-login/erased")

        machine.succeed("printf 'login:\\n  show-clock: false\\n' > /tmp/lys-login/root.yaml")
        machine.succeed("lys-login apply-config /tmp/lys-login/root.yaml")
        applied = machine.succeed("cat /var/lib/lys-login/greeter/runtime.yaml")
        if "show-clock: false" not in applied:
            raise Exception(f"root's change is not in the login screen's changes:\n{applied}")

        machine.succeed("printf 'login:\\n  background-color: \"#ff0000\"\\n' > /tmp/lys-login/settings.yaml")
        machine.succeed("chmod 0644 /tmp/lys-login/settings.yaml")
        out = machine.succeed(
            "su paula -c 'pkexec --disable-internal-agent lys-login apply-config /tmp/lys-login/settings.yaml' 2>&1"
        )
        applied = machine.succeed("cat /var/lib/lys-login/greeter/runtime.yaml")
        if "#ff0000" not in applied:
            raise Exception(f"the change lys-settings applies as root is not there ({out}):\n{applied}")

        machine.succeed("install -m 0666 /dev/null ${lastWord}")
        machine.succeed(
            "systemd-run --unit=lys-login-vm-remote-client ${pkgs.sshpass}/bin/sshpass -p ${password}"
            " ${pkgs.openssh}/bin/ssh -o StrictHostKeyChecking=no -o PubkeyAuthentication=no"
            " paula@localhost ${remoteSession}"
        )
        machine.wait_until_succeeds("test -e /tmp/lys-login/remote", timeout=30)
        machine.succeed("systemctl restart lys-login-network-hold.service")
        machine.succeed("pgrep -u paula -f ${remoteSession}")

        # The driver starts QEMU without allow_reboot, so `reboot()` only
        # disconnects: powering off and starting the same disk image again is
        # the boot the erased root has to survive.
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("multi-user.target")
        machine.wait_for_unit("greetd.service")
        machine.wait_until_succeeds("pgrep -u greeter lys-wm", timeout=180)
        machine.fail("test -e /var/lib/lys-login/erased")
        last_word = machine.succeed("cat ${lastWord}")
        if "${networkAddress}" not in last_word:
            raise Exception(f"the network was gone before the remote session ended at shutdown: {last_word}")
        applied = machine.succeed("cat /var/lib/lys-login/greeter/runtime.yaml")
        if "#ff0000" not in applied:
            raise Exception(f"the login screen's changes did not survive the reboot:\n{applied}")
        await_red("greeter after the reboot")
        greeter_never_failed(machine)
      '';
    }
  ];
in
  vm.suite {
    name = "lys-login-vms-greetd";
    displayManager = "greetd.service";
    journal = "-t lys-greeter";
    node = {
      imports = [self.nixosModules.lys-login vm.module vm.systemAccount erasedRoot ./late-udmabuf-grant.nix] ++ map (s: s.module) scenarios;
      users.users.spare.uid = 30500;
      services.timesyncd.enable = false;
      programs.lys-login.greeter = {
        enable = true;
        displayManager = "greetd";
        renderer = "software";
        graphicsWrapper = journald;
        session = {
          dirs = [];
          x11Dirs = [];
          command = "${session}";
        };
      };
    };
    scenarios = map (s: s // {script = nodes: helpers + s.script nodes;}) scenarios;
    globalTimeout = 900;
  }
