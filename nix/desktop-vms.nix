{self, ...}: {
  perSystem = {
    lib,
    pkgs,
    ...
  }: let
    packages = self.packages.${pkgs.stdenv.hostPlatform.system};
    indent = script: lib.concatMapStringsSep "\n" (line: lib.optionalString (line != "") "        ${line}") (lib.splitString "\n" script);
    scenarios = name: list: let
      names = map (scenario: scenario.name) list;
    in
      assert lib.assertMsg (lib.allUnique names) "${name}: scenario names repeat: ${toString names}";
        import ./vm-test pkgs {
          inherit name;
          nodes.machine.imports = map (scenario: scenario.module) list;
          testScript = ''
            import traceback

            failed = []
            ${lib.concatMapStrings (scenario: let
                quoted = builtins.toJSON scenario.name;
              in ''
                try:
                    with subtest(${quoted}):
                ${indent scenario.script}
                except Exception:
                    traceback.print_exc()
                    failed.append(${quoted})
              '')
              list}
            assert not failed, f"these scenarios failed: {', '.join(failed)}"
          '';
        };
    x86 = lib.optionals pkgs.stdenv.hostPlatform.isx86_64;
    secondOutput = "/sys/class/drm/card1-Virtual-2";
    inherit
      (import ../wm/nix/screencast-scenario.nix {
        inherit pkgs;
        lysShell = self.nixosModules.lys-shell;
        portal = "lys-shell";
        seconds = 10;
        parts.shares = ["captures" "xwayland" "firefox" "chromium" "electron"];
      })
      shares
      ;
    session = name: scenarios:
      import ../wm/nix/session-vm.nix {
        inherit pkgs name scenarios;
        module = self.nixosModules.lys-wm;
        devices = ["virtio-gpu-pci" "virtio-gpu-pci"];
        memorySize = 4096;
        cores = 4;
      };
  in {
    checks =
      {
        lys-desktop-vms-system = scenarios "lys-desktop-vms-system" (
          [
            (import ../lib/nix/kms-vm.nix packages.drm-tests)
            (import ../settings/nix/users-vm.nix {inherit self pkgs;})
            (import ../desktop/nix/network-vm.nix {
              vmTests = packages.desktop-vm-tests;
              lysShell = self.nixosModules.lys-shell;
              inherit lib;
            })
            (import ../desktop/nix/bluetooth-vm.nix {
              vmTests = packages.desktop-vm-tests;
              inherit (packages) btvirt;
            })
            (import ../secrets/nix/tests/activation-vm.nix self)
            (import ../power/nix/pause-vm.nix self)
            (import ../power/nix/nap-vm.nix self)
          ]
          ++ x86 [
            (import ../polkit/tests/polkit-vm.nix {
              inherit pkgs;
              inherit (packages) lys-polkit;
            })
            (import ../shell/tests/clockwatch-vm.nix {inherit pkgs lib self;})
          ]
        );
      }
      // lib.optionalAttrs pkgs.stdenv.hostPlatform.isx86_64 {
        lys-desktop-vms-session = session "lys-desktop-vms-session" [
          (import ../shell/tests/lys-wm-vm.nix {inherit pkgs self;})
          (import ../wm/nix/xembed-tray.nix {
            inherit pkgs;
            lysShell = self.nixosModules.lys-shell;
          })
          (import ./update-vm.nix {inherit pkgs self;})
        ];
        lys-desktop-vms-idle = session "lys-desktop-vms-idle" [
          (import ./idle-vm.nix {inherit pkgs self;})
        ];
        lys-desktop-vms-screencast = session "lys-desktop-vms-screencast" [
          (shares
            // {
              machineConfig = {
                imports = [shares.machineConfig];
                systemd.services.second-output-off = {
                  requiredBy = ["greetd.service"];
                  before = ["greetd.service"];
                  serviceConfig.Type = "oneshot";
                  script = ''
                    udevadm wait --settle --timeout=60 ${secondOutput}
                    echo off > ${secondOutput}/status
                  '';
                };
              };
            })
        ];
      };
  };
}
