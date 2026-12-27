{
  inputs,
  self,
  ...
}: {
  perSystem = {
    lib,
    pkgs,
    self',
    system,
    ...
  }: let
    module = self.nixosModules.lys-wm;
    vms = args: import ./session-vm.nix ({inherit pkgs module;} // args);
    desktop = group: scenarios:
      vms {
        name = "lys-wm-vms-${group}";
        memorySize = 4096;
        inherit scenarios;
      };
    screencast = import ./screencast-scenario.nix {
      inherit pkgs;
      portal = "wlr";
      seconds = 10;
      parts = {
        captures = ["captures" "xwayland" "tabs"];
        browsers = ["firefox" "chromium" "electron"];
      };
    };
    unfree = import inputs.nixpkgs {
      inherit system;
      config.allowUnfreePredicate = p: builtins.elem (pkgs.lib.getName p) ["intellij-idea" "steam" "steam-unwrapped"];
    };
    xwaylandApp = app:
      import ./session-vm.nix {
        inherit module;
        pkgs = unfree;
        name = "lys-wm-vms-xwayland-${app}";
        memorySize = 6144;
        cores = 4;
        diskSize = 8192;
        timeout = 1800;
        scenarios = [
          (import ./xwayland-apps.nix {
            inherit app;
            pkgs = unfree;
          })
        ];
      };
  in {
    legacyPackages.vm-steam = xwaylandApp "steam";
    legacyPackages.vm-xwayland-idea = xwaylandApp "idea";
    legacyPackages.vm-pace-drm = import ./pace-drm.nix {
      inherit pkgs module;
      inherit (self'.packages) lys-wm;
    };
    checks = {
      vms-desktop = desktop "desktop" [
        {name = "drm";}
        {
          name = "hdr-refused";
          lysWMConfig = ''
            outputs:
              - match: "*"
                hdr: true
          '';
          scripts = [
            (pkgs.writeText "hdr-refused.py" ''
              machine.succeed("journalctl -b --no-pager -t lys-wm | grep 'output Virtual-1 stays SDR'")
            '')
          ];
        }
        {
          name = "rtkit";
          machineConfig = {lib, ...}: {
            security.pam.loginLimits = lib.mkForce [];
            security.rtkit.enable = true;
          };
          scripts = [./rtkit.py];
        }
      ];
      vms-desktop-maintenance = desktop "desktop-maintenance" [
        (import ./autostart.nix pkgs)
        (import ./upgrade.nix pkgs)
      ];
      vms-apps = desktop "apps" [
        (import ./apps.nix pkgs)
      ];
      vms-share = desktop "share" [
        (import ./xdnd.nix pkgs)
        screencast.captures
      ];
      vms-share-browsers = desktop "share-browsers" [
        screencast.browsers
      ];
      vms-gpus = vms {
        name = "lys-wm-vms-gpus";
        devices = ["virtio-gpu-pci,id=gpu0" "virtio-gpu-pci,id=gpu1"];
        scenarios = [
          {
            name = "configured-gpu";
            lysWMConfig = "gpu: card1";
            rendersOn = "card1";
            outputs = ["Virtual-1" "Virtual-2"];
          }
          (import ./xwayland.nix pkgs)
          {
            name = "two-gpus";
            outputs = ["Virtual-1" "Virtual-2"];
            unplug = {
              card = "card1";
              outputs = ["Virtual-1"];
            };
            scripts = [
              (pkgs.writeText "two-gpus.py" ''
                machine.succeed("journalctl -b --no-pager -t lys-wm | grep 'Virtual-2 in .* scans out no linear buffer of the primary GPU, so its frames take a CPU copy'")
              '')
            ];
          }
          (import ./lid.nix pkgs)
        ];
      };
      vms-vkms = vms {
        name = "lys-wm-vms-vkms";
        devices = ["virtio-gpu-pci" "virtio-mouse-pci"];
        kernelParams = ["log_buf_len=64M"];
        scenarios = [
          (import ./splash-handover.nix pkgs)
          {
            name = "display-only";
            outputs = ["Virtual-1" "Virtual-2"];
            kernelModules.vkms = "";
            scripts = [
              (pkgs.writeText "display-only.py" ''
                machine.succeed("journalctl -b --no-pager -t lys-wm | grep 'reach the screen through the primary GPU.s linear buffers'")
                machine.fail("journalctl -b --no-pager -t lys-wm | grep 'scans out no linear buffer'")
              '')
            ];
          }
          (import ./cursor.nix pkgs)
        ];
      };
      vms-go-tests = import ./go-test-vms.nix {
        inherit pkgs;
        inherit (self'.packages) lys-wm;
      };
      hm-module = let
        homeWith = extra: settings:
          (inputs.home-manager.lib.homeManagerConfiguration {
            inherit pkgs;
            modules = [
              self.homeModules.lys-wm
              {
                home = {
                  username = "alice";
                  homeDirectory = "/home/alice";
                  stateVersion = "25.11";
                };
                programs.lys-wm = {
                  enable = true;
                  inherit settings;
                };
              }
              extra
            ];
          }).config;
        home = homeWith {};
        bellOff = ".config/pipewire/pipewire.conf.d/90-lys-no-x11-bell.conf";
        withPipewire = homeWith {
          services.pipewire = {
            enable = true;
            configs."10-rate"."context.properties"."default.clock.rate" = 48000;
          };
        } {};
        configOf = config: config.xdg.configFile."lys-wm/config.yaml";
        old = home {gaps.inner = 3;};
        new = home {
          gaps.inner = 3;
          binds = [
            {
              chord = "SUPER + A";
              action = "exec lys-wm-reloaded";
            }
          ];
        };
        unmanaged = home {};
        withBash = homeWith {programs.bash.enable = true;} {};
        withClients = homeWith {programs.lys-wm.clients."lys-shell.service" = pkgs.hello;} {};
        disabled = homeWith {programs.lys-wm.enable = lib.mkForce false;} {};
        sessionVars = "${unmanaged.home.sessionVariablesPackage}/etc/profile.d/hm-session-vars.sh";
        refused = pkgs.testers.testBuildFailure (configOf (home {bogus_key = 1;})).source;
        activation = pkgs.writeText "lys-wm-reload-activation" new.home.activation.lys-wm-reload.data;
        wm = self'.packages.lys-wm;
        olderWM = pkgs.writeText "older-lys-wm.py" ''
          import json, socket, sys
          server = socket.socket(socket.AF_UNIX)
          server.bind(sys.argv[1])
          server.listen()
          with open(sys.argv[2], "a") as log:
              while True:
                  conn, _ = server.accept()
                  with conn:
                      request = json.loads(conn.makefile().readline())
                      log.write(json.dumps(request) + "\n")
                      log.flush()
                      if request["request"] == "dispatch":
                          error = 'compositor: reload: config.yaml:4: binds[0].action: bad action: unknown action "exec"'
                      else:
                          error = f'ipc: bad request: unknown request "{request["request"]}" (known: version, outputs)'
                      conn.sendall(json.dumps({"version": 1, "error": error}).encode() + b"\n")
        '';
      in
        assert (configOf new).target == ".config/lys-wm/config.yaml";
        assert !(unmanaged.xdg.configFile ? "lys-wm/config.yaml");
        assert !(unmanaged.home.activation ? lys-wm-reload);
        assert builtins.elem "reloadSystemd" new.home.activation.lys-wm-reload.after;
        assert unmanaged.wayland.systemd.target == "lys-wm-session.target";
        assert (homeWith {wayland.systemd.target = "other-session.target";} {}).wayland.systemd.target == "other-session.target";
        assert disabled.wayland.systemd.target == "graphical-session.target";
        assert !(disabled.home.file ? ".profile");
        assert unmanaged.programs.ghostty.enable && !unmanaged.programs.foot.enable;
        assert !(homeWith {programs.ghostty.enable = false;} {}).programs.ghostty.enable;
          pkgs.runCommand "lys-wm-hm-module" {nativeBuildInputs = [pkgs.python3];} ''
            grep -qx 1 ${refused}/testBuildFailure.exit
            grep -qxF '. "${sessionVars}"' ${unmanaged.home-files}/.profile
            grep -qF '${withBash.home.sessionVariablesPackage}/etc/profile.d/hm-session-vars.sh' ${withBash.home-files}/.profile
            grep -Eq '"module.x11.bell": ?false' ${unmanaged.home-files}/${bellOff}
            grep -Eq '"module.x11.bell": ?false' ${withPipewire.home-files}/${bellOff}
            grep -Eq '"default.clock.rate": ?48000' ${withPipewire.home-files}/.config/pipewire/pipewire.conf.d/10-rate.conf
            grep -q 'lys-wm/config.yaml:[0-9]*: bogus_key: unknown key' ${refused}/testBuildFailure.log
            grep -qx '  inner: 3' ${(configOf new).source}
            grep -qx -- '- action: exec lys-wm-reloaded' ${(configOf new).source}

            export HOME=$TMPDIR/home XDG_RUNTIME_DIR=$TMPDIR/run WAYLAND_DISPLAY=
            export XDG_CONFIG_HOME=$HOME/.config
            install -d -m 0700 "$XDG_RUNTIME_DIR"
            mkdir -p "$XDG_CONFIG_HOME/lys-wm" generation/home-files/.config/lys-wm
            ln -s ${(configOf old).source} "$XDG_CONFIG_HOME/lys-wm/config.yaml"
            install -m 0644 ${(configOf old).source} warned.yaml
            install -m 0644 ${(configOf old).source} refused.yaml

            sockets() { { find "$XDG_RUNTIME_DIR/lys-wm" -name '*.sock' 2>/dev/null || true; } | sort; }
            start() {
              local before binary=$1
              shift
              before=$(sockets)
              "$binary" --backend headless --renderer soft "$@" >> lys-wm.log 2>&1 &
              for _ in $(seq 600); do
                [ "$(sockets | wc -l)" -gt "$(printf '%s' "$before" | grep -c .)" ] && break
                sleep 0.1
              done
              comm -13 <(printf '%s\n' "$before") <(sockets) | grep .
            }
            PATH=${wm}/bin:${self'.packages.lys-ctl}/bin:$PATH
            mkdir other
            cp ${wm}/bin/lys-wm other/lys-wm
            first=$(start lys-wm)
            second=$(start lys-wm)
            warned=$(start lys-wm --config "$PWD/warned.yaml")
            refusing=$(start lys-wm --config "$PWD/refused.yaml")
            other=$(start "$PWD/other/lys-wm")
            python3 -c 'import socket, sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "$XDG_RUNTIME_DIR/lys-wm/stale.sock"
            older=$XDG_RUNTIME_DIR/lys-wm/older.sock
            python3 ${olderWM} "$older" older.log &
            for _ in $(seq 600); do
              [ -S "$older" ] && break
              sleep 0.1
            done
            [ -S "$older" ]
            echo 'bogus_key: 1' > warned.yaml
            echo 'binds: [' > refused.yaml
            ln -sf ${(configOf new).source} "$XDG_CONFIG_HOME/lys-wm/config.yaml"

            activate() {
              oldGenPath=$PWD/generation bash -euo pipefail -c 'run() { "$@"; }; source "$1"' activate ${activation} 2> activation.log
            }
            reloaded() { LYS_WM_SOCKET=$1 lysctl compositor binds | grep -q 'exec lys-wm-reloaded'; }

            ln -sf ${(configOf new).source} generation/home-files/.config/lys-wm/config.yaml
            activate || { echo 'an unchanged config.yaml reloaded the sessions' >&2; cat activation.log >&2; exit 1; }
            if reloaded "$first" || reloaded "$second" || [ -s activation.log ]; then
              echo 'an unchanged config.yaml reloaded the sessions' >&2; exit 1
            fi

            ln -sf ${(configOf old).source} generation/home-files/.config/lys-wm/config.yaml
            if activate; then
              echo 'a refused reload did not fail the switch' >&2; cat activation.log >&2; exit 1
            fi
            cat activation.log
            reloaded "$first"
            reloaded "$second"
            grep -q "^$warned: .*bogus_key: unknown key" activation.log
            grep -q "^$refusing: lysctl compositor reload: " activation.log
            if grep -e "$first" -e "$second" -e stale.sock activation.log; then
              echo 'the switch printed problems for sessions that had none' >&2; exit 1
            fi
            skipped() {
              grep -qx "$1: runs another lys-wm than this config was checked against; it takes the config when it upgrades or at the next login" activation.log
              [ "$(grep -c "^$1: " activation.log)" = 1 ]
            }
            skipped "$other"
            skipped "$older"
            if reloaded "$other"; then
              echo 'the switch reloaded a session that runs another lys-wm' >&2; exit 1
            fi
            LYS_WM_SOCKET=$older ${toString withClients.systemd.user.services.lys-wm-upgrade.Service.ExecStartPost} 2> clients.log || {
              echo 'an upgrade an older lys-wm refused failed the unit that restarts its clients' >&2; cat clients.log >&2; exit 1
            }
            grep -q 'speaks IPC version 1' clients.log
            if grep -q '"dispatch"' older.log; then
              echo 'the switch reloaded a session of an older lys-wm' >&2; exit 1
            fi

            install -m 0644 ${(configOf old).source} refused.yaml
            activate || { echo 'sessions of another lys-wm failed the switch' >&2; cat activation.log >&2; exit 1; }
            cat activation.log
            skipped "$other"
            skipped "$older"
            if grep -e "$first" -e "$second" -e "$refusing" -e stale.sock activation.log; then
              echo 'the switch printed problems for sessions that had none' >&2; exit 1
            fi
            touch $out
          '';
      module = let
        system' = extra:
          inputs.nixpkgs.lib.nixosSystem {
            modules =
              [
                module
                {
                  nixpkgs.hostPlatform = system;
                  programs.lys-wm.enable = true;
                  services.greetd.enable = true;
                  boot.loader.grub.enable = false;
                  fileSystems."/" = {
                    device = "nodev";
                    fsType = "tmpfs";
                  };
                  system.stateVersion = "25.11";
                }
              ]
              ++ extra;
          };
        machine = system' [];
        withShell =
          (system' [
            self.nixosModules.lys-shell
            {
              programs.lys-shell = {
                enable = true;
                systemd.enable = true;
              };
            }
          ]).config.systemd.user.services;
        shellPackage = self'.packages.lys-shell;
        sessions = machine.config.services.displayManager.sessionData.desktops;
      in
        assert builtins.elem self'.packages.lys-wm machine.config.xdg.portal.configPackages;
        assert builtins.elem pkgs.ghostty.outPath (map toString machine.config.environment.systemPackages);
        assert !builtins.elem pkgs.ghostty.outPath (map toString (system' [{programs.lys-wm.terminalPackage = null;}]).config.environment.systemPackages);
        assert !machine.config.programs.foot.enable;
        assert builtins.all (a: a.assertion) machine.config.assertions;
        assert !machine.config.xdg.portal.enable;
        assert !machine.config.xdg.portal.wlr.enable;
        assert !builtins.elem pkgs.xdg-desktop-portal-gtk machine.config.xdg.portal.extraPortals;
        assert builtins.elem "lys-wm" machine.config.services.displayManager.sessionData.sessionNames;
        assert machine.config.systemd.user.services.lys-wm-upgrade.serviceConfig.ExecStart == "${self'.packages.lys-ctl}/bin/lysctl compositor upgrade --notice ${self'.packages.lys-wm}/bin/lys-wm";
        assert machine.config.systemd.user.services.lys-wm-upgrade.wantedBy == ["lys-wm-session.target"];
        assert machine.config.systemd.user.services.lys-wm-upgrade.serviceConfig.SuccessExitStatus == 4;
        assert !(machine.config.systemd.user.services.lys-wm-upgrade.serviceConfig ? ExecStartPost);
        assert !withShell.lys-shell.restartIfChanged && !withShell.xdg-desktop-portal-lys-shell.restartIfChanged;
        assert builtins.elem shellPackage withShell.lys-wm-upgrade.restartTriggers;
        assert builtins.match ".* lys-shell.service xdg-desktop-portal-lys-shell.service" (builtins.head withShell.lys-wm-upgrade.serviceConfig.ExecStartPost) != null;
          pkgs.runCommand "lys-wm-module" {} ''
            grep -q "^Exec=${self'.packages.lys-wm}/bin/lys-wm --systemd --holder$" ${sessions}/share/wayland-sessions/lys-wm.desktop
            touch $out
          '';
    };
  };
}
