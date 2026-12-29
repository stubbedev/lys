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
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-notes;
    home =
      (inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules = [
          self.homeModules.lys-notes
          {
            home = {
              username = "u";
              homeDirectory = "/home/u";
              stateVersion = "25.11";
            };
            services.lys-notes.enable = true;
          }
        ];
      }).config;
    nixos =
      (inputs.nixpkgs.lib.nixosSystem {
        inherit (pkgs.stdenv.hostPlatform) system;
        modules = [
          self.nixosModules.lys-notes
          {
            services.lys-notes.enable = true;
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
    checks.package = pkgs.runCommand "lys-notes-package" {} ''
      test -x ${pkg}/bin/lys-notes
      grep -qxF 'ExecStart=${pkg}/bin/lys-notes' ${pkg}/lib/systemd/user/lys-notes.service
      grep -qxF 'BusName=dev.stubbe.lys.Notes1' ${pkg}/lib/systemd/user/lys-notes.service
      if grep -q '^WantedBy=' ${pkg}/lib/systemd/user/lys-notes.service; then echo 'lys-notes.service is installed into a target; only D-Bus starts it' >&2; exit 1; fi
      grep -qxF 'Exec=${pkg}/bin/lys-notes' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Notes1.service
      grep -qxF 'SystemdService=lys-notes.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Notes1.service
      test -x ${pkg}/bin/lys-notes-client
      grep -qxF 'Exec=${pkg}/bin/lys-notes-client --service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.NotesClient1.service
      grep -qxF 'SystemdService=lys-notes-client.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.NotesClient1.service
      grep -qxF 'ExecStart=${pkg}/bin/lys-notes-client --service' ${pkg}/lib/systemd/user/lys-notes-client.service
      if grep -q '^WantedBy=' ${pkg}/lib/systemd/user/lys-notes-client.service; then echo 'lys-notes-client.service is installed into a target; only D-Bus starts it' >&2; exit 1; fi
      grep -qxF 'Exec=lys-notes-client %u' ${pkg}/share/applications/dev.stubbe.lys.notes.desktop
      test -f ${pkg}/share/icons/hicolor/scalable/apps/lys-notes-client.svg
      touch $out
    '';

    checks.hm-module = pkgs.runCommand "lys-notes-hm-module" {} ''
      ${fail (home.xdg.dataFile."dbus-1/services/dev.stubbe.lys.Notes1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.Notes1.service") "the activation file is not the package's"}
      ${fail (home.xdg.configFile."systemd/user/lys-notes.service".source != "${pkg}/lib/systemd/user/lys-notes.service") "the unit is not the package's"}
      ${fail (home.xdg.dataFile."dbus-1/services/dev.stubbe.lys.NotesClient1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.NotesClient1.service") "the window's activation file is not the package's"}
      ${fail (home.xdg.configFile."systemd/user/lys-notes-client.service".source != "${pkg}/lib/systemd/user/lys-notes-client.service") "the window's unit is not the package's"}
      ${fail (!lib.elem pkg home.home.packages) "the window is not in the profile"}
      touch $out
    '';

    checks.nixos-module = pkgs.runCommand "lys-notes-nixos-module" {} ''
      ${fail (!lib.elem pkg nixos.services.dbus.packages) "lys-notes is not in services.dbus.packages"}
      ${fail (!lib.elem pkg nixos.systemd.packages) "lys-notes is not in systemd.packages"}
      ${fail (!lib.elem pkg nixos.environment.systemPackages) "the window is not in the system"}
      touch $out
    '';
  };
}
