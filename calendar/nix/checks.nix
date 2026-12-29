{
  self,
  inputs,
  ...
}: {
  perSystem = {
    lib,
    pkgs,
    ...
  }: let
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-calendar;
    home =
      (inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules = [
          self.homeModules.lys-calendar
          {
            home = {
              username = "u";
              homeDirectory = "/home/u";
              stateVersion = "25.11";
            };
            services.lys-calendar.enable = true;
          }
        ];
      }).config;
    nixos =
      (inputs.nixpkgs.lib.nixosSystem {
        inherit (pkgs.stdenv.hostPlatform) system;
        modules = [
          self.nixosModules.lys-calendar
          {
            services.lys-calendar.enable = true;
            boot.loader.grub.enable = false;
            fileSystems."/" = {
              device = "none";
              fsType = "tmpfs";
            };
            system.stateVersion = "25.11";
          }
        ];
      }).config;
    fail = cond: message: lib.optionalString cond "echo ${lib.escapeShellArg message} >&2; exit 1";
  in {
    checks.package = pkgs.runCommand "lys-calendar-package" {} ''
      test -x ${pkg}/bin/lys-calendar
      grep -qxF 'ExecStart=${pkg}/bin/lys-calendar' ${pkg}/lib/systemd/user/lys-calendar.service
      grep -qxF 'BusName=dev.stubbe.lys.Calendar1' ${pkg}/lib/systemd/user/lys-calendar.service
      if grep -q '^WantedBy=' ${pkg}/lib/systemd/user/lys-calendar.service; then echo 'lys-calendar.service is installed into a target; only D-Bus starts it' >&2; exit 1; fi
      grep -qxF 'Exec=${pkg}/bin/lys-calendar' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Calendar1.service
      grep -qxF 'SystemdService=lys-calendar.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Calendar1.service
      touch $out
    '';

    checks.hm-module = pkgs.runCommand "lys-calendar-hm-module" {} ''
      ${fail (home.xdg.dataFile."dbus-1/services/dev.stubbe.lys.Calendar1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.Calendar1.service") "the activation file is not the package's"}
      ${fail (home.xdg.configFile."systemd/user/lys-calendar.service".source != "${pkg}/lib/systemd/user/lys-calendar.service") "the unit is not the package's"}
      ${fail (!lib.elem pkg home.home.packages) "lys-calendar is not in the profile, where lys-accounts looks for it"}
      ${fail (!home.services.lys-accounts.enable) "lys-calendar does not bring lys-accounts"}
      touch $out
    '';

    checks.nixos-module = pkgs.runCommand "lys-calendar-nixos-module" {} ''
      ${fail (!lib.elem pkg nixos.services.dbus.packages) "lys-calendar is not in services.dbus.packages"}
      ${fail (!lib.elem pkg nixos.systemd.packages) "lys-calendar is not in systemd.packages"}
      ${fail (!lib.elem pkg nixos.environment.systemPackages) "lys-calendar is not in the system profile, where lys-accounts looks for it"}
      ${fail (!nixos.services.lys-accounts.enable) "lys-calendar does not bring lys-accounts"}
      touch $out
    '';
  };
}
