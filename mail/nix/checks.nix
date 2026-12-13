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
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-mail;
    home = accounts:
      (inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules = [
          self.homeModules.lys-mail
          {
            home = {
              username = "u";
              homeDirectory = "/home/u";
              stateVersion = "25.11";
            };
            services.lys-mail = {
              enable = true;
              inherit accounts;
            };
          }
        ];
      }).config;
    configured = home [
      {
        id = "work";
        identity.address = "ada@example.org";
        imap.host = "imap.example.org";
        smtp.host = "smtp.example.org";
      }
    ];
    bare = home [];
    nixos =
      (inputs.nixpkgs.lib.nixosSystem {
        inherit (pkgs.stdenv.hostPlatform) system;
        modules = [
          self.nixosModules.lys-mail
          {
            services.lys-mail.enable = true;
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
    checks.package = pkgs.runCommand "lys-mail-package" {} ''
      test -x ${pkg}/bin/lys-mail
      test -x ${pkg}/bin/lys-mail-body
      grep -qxF 'ExecStart=${pkg}/bin/lys-mail' ${pkg}/lib/systemd/user/lys-mail.service
      grep -qxF 'BusName=dev.stubbe.lys.Mail1' ${pkg}/lib/systemd/user/lys-mail.service
      grep -qxF 'Exec=${pkg}/bin/lys-mail' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Mail1.service
      grep -qxF 'SystemdService=lys-mail.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Mail1.service
      touch $out
    '';

    checks.hm-module = pkgs.runCommand "lys-mail-hm-module" {} ''
      ${fail (configured.xdg.dataFile."dbus-1/services/dev.stubbe.lys.Mail1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.Mail1.service") "the activation file is not the package's"}
      ${fail (configured.xdg.configFile."systemd/user/graphical-session.target.wants/lys-mail.service".source != "${pkg}/lib/systemd/user/lys-mail.service") "the graphical session does not start the package's unit"}
      ${fail (bare.xdg.configFile ? "lys-mail/accounts.yaml") "no accounts still writes an accounts file"}
      grep -qxF 'accounts:' ${configured.xdg.configFile."lys-mail/accounts.yaml".source}
      grep -qF 'id: work' ${configured.xdg.configFile."lys-mail/accounts.yaml".source}
      touch $out
    '';

    checks.nixos-module = pkgs.runCommand "lys-mail-nixos-module" {} ''
      ${fail (!lib.elem pkg nixos.services.dbus.packages) "lys-mail is not in services.dbus.packages"}
      ${fail (!lib.elem pkg nixos.systemd.packages) "lys-mail is not in systemd.packages"}
      ${fail (!lib.elem "graphical-session.target" nixos.systemd.user.services.lys-mail.wantedBy) "the graphical session does not start lys-mail"}
      touch $out
    '';
  };
}
