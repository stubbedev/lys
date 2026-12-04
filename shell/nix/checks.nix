{ self, inputs, ... }:
{
  perSystem =
    {
      pkgs,
      lib,
      lysGo,
      ...
    }:
    let
      pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-shell;
      nixosWith =
        shell:
        (inputs.nixpkgs.lib.nixosSystem {
          modules = [
            self.nixosModules.lys-shell
            {
              nixpkgs.hostPlatform = pkgs.stdenv.hostPlatform.system;
              system.stateVersion = "26.05";
              programs.lys-shell = {
                enable = true;
              }
              // shell;
            }
          ];
        }).config;
      homeWith =
        shell:
        (lib.evalModules {
          modules = [
            (import ./hm-module.nix self)
            {
              config._module.args = { inherit pkgs; };
              options = {
                assertions = lib.mkOption { type = lib.types.anything; };
                home.packages = lib.mkOption { type = lib.types.listOf lib.types.package; };
                systemd = lib.mkOption { type = lib.types.anything; };
                xdg = lib.mkOption { type = lib.types.anything; };
              };
              config.programs.lys-shell = {
                enable = true;
              }
              // shell;
            }
          ];
        }).config;
      notificationsActivation = import ./notifications-activation.nix pkg;
    in
    {
      checks =
        lib.optionalAttrs pkgs.stdenv.hostPlatform.isx86_64 {
          lys-shell-hyprland-vms = pkgs.callPackage ../tests/hyprland-vm.nix {
            inherit self lysGo;
          };
        }
        // {
          # Every wrapped binary finds the Vulkan loader: lys-ui renders on
          # the GPU through it and silently stays on the CPU without it, and
          # NixOS has no global library path to fall back on.
          # The modules install the settings app unless told not to.
          lys-shell-settings-app =
            let
              settingsPkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-settings;
              nixos = enable: (nixosWith { settingsApp.enable = enable; }).environment.systemPackages;
              home = enable: (homeWith { settingsApp.enable = enable; }).home.packages;
              has = packages: lib.elem settingsPkg packages;
            in
            pkgs.runCommand "lys-shell-settings-app" { } ''
              ${lib.optionalString (!has (nixos true)) "echo 'NixOS: enabled, and not installed' >&2; exit 1"}
              ${lib.optionalString (has (nixos false)) "echo 'NixOS: disabled, and installed' >&2; exit 1"}
              ${lib.optionalString (!has (home true)) "echo 'home-manager: enabled, and not installed' >&2; exit 1"}
              ${lib.optionalString (has (home false)) "echo 'home-manager: disabled, and installed' >&2; exit 1"}
              touch $out
            '';
          # A notification sent before the shell is up waits for the shell:
          # the modules hand org.freedesktop.Notifications to the bus, which
          # starts the user service for it, only when there is that service.
          # Installing the package alone claims the name nowhere.
          lys-shell-notifications-activation =
            let
              nixosActivations =
                systemd:
                builtins.filter (p: (p.name or "") == "lys-shell-notifications-activation")
                  (nixosWith { systemd.enable = systemd; }).services.dbus.packages;
              nixosUnit = (nixosWith { systemd.enable = true; }).systemd.user.services.lys-shell;
              homeActivation =
                systemd:
                (homeWith { systemd.enable = systemd; })
                .xdg.dataFile."dbus-1/services/org.freedesktop.Notifications.service".source or null;
              activated = nixosActivations true;
            in
            pkgs.runCommand "lys-shell-notifications-activation" { } ''
              grep -qx 'Name=org.freedesktop.Notifications' ${notificationsActivation}
              grep -qx 'SystemdService=lys-shell.service' ${notificationsActivation}
              grep -qx 'Exec=${pkg}/bin/lys-shell shell' ${notificationsActivation}
              if grep -rlx 'Name=org.freedesktop.Notifications' ${pkg}/share/dbus-1; then
                echo "the package claims org.freedesktop.Notifications wherever it is installed" >&2; exit 1
              fi
              ${lib.optionalString (builtins.length activated != 1) "echo 'NixOS: systemd.enable, and the bus has no activation for the notifications' >&2; exit 1"}
              ${lib.optionalString (nixosActivations false != [ ]) "echo 'NixOS: systemd disabled, and the bus activates a unit that does not exist' >&2; exit 1"}
              ${lib.optionalString (!lib.elem "graphical-session.target" nixosUnit.requisite) "echo 'NixOS: an activation outside the session starts the shell with no compositor' >&2; exit 1"}
              ${lib.optionalString (homeActivation true != notificationsActivation) "echo 'home-manager: systemd.enable, and the bus has no activation for the notifications' >&2; exit 1"}
              ${lib.optionalString (homeActivation false != null) "echo 'home-manager: systemd disabled, and the bus activates a unit that does not exist' >&2; exit 1"}
              ${lib.concatMapStrings (p: ''
                cmp ${p}/share/dbus-1/services/org.freedesktop.Notifications.service ${notificationsActivation}
              '') activated}
              touch $out
            '';
          lys-shell-wrapper-vulkan = pkgs.runCommand "lys-shell-wrapper-vulkan" { } ''
            for bin in ${lib.concatMapStringsSep " " (b: "${pkg}/bin/${b}") pkg.wrapped}; do
              grep -q "${lib.getLib pkgs.vulkan-loader}/lib" "$bin" || { echo "$bin lacks the Vulkan loader on its library path" >&2; exit 1; }
            done
            touch $out
          '';
        };
    };
}
