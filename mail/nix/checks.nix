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
    home = settings:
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
            services.lys-mail = {enable = true;} // settings;
          }
        ];
      }).config;
    configured = home {
      accounts = [
        {
          id = "work";
          identity.address = "ada@example.org";
          imap.host = "imap.example.org";
          smtp.host = "smtp.example.org";
        }
      ];
    };
    signingIn = home {
      accounts = [
        {
          id = "gmail";
          identity.address = "ada@gmail.example";
          oauth = "google";
        }
      ];
      oauthClients.google.client-id = "1234-abcd.apps.googleusercontent.com";
    };
    bare = home {};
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
      test -x ${pkg}/bin/lys-mail-client
      test -x ${pkg}/bin/lys-docthumb
      grep -qxF 'Exec=${pkg}/bin/lys-mail-client --service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.MailClient1.service
      grep -qxF 'SystemdService=lys-mail-client.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.MailClient1.service
      grep -qxF 'ExecStart=${pkg}/bin/lys-mail-client --service' ${pkg}/lib/systemd/user/lys-mail-client.service
      grep -qxF 'SyslogIdentifier=lys-mail-client' ${pkg}/lib/systemd/user/lys-mail-client.service
      if grep -q '^WantedBy=' ${pkg}/lib/systemd/user/lys-mail-client.service; then echo 'lys-mail-client.service is installed into a target; only D-Bus starts it' >&2; exit 1; fi
      grep -qxF 'Exec=lys-mail-client %u' ${pkg}/share/applications/dev.stubbe.lys.mail.desktop
      grep -qxF 'MimeType=x-scheme-handler/mailto;' ${pkg}/share/applications/dev.stubbe.lys.mail.desktop
      test -f ${pkg}/share/icons/hicolor/scalable/apps/lys-mail-client.svg
      touch $out
    '';

    checks.hm-module = pkgs.runCommand "lys-mail-hm-module" {} ''
      ${fail (configured.xdg.dataFile."dbus-1/services/dev.stubbe.lys.Mail1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.Mail1.service") "the activation file is not the package's"}
      ${fail (configured.xdg.configFile."systemd/user/graphical-session.target.wants/lys-mail.service".source != "${pkg}/lib/systemd/user/lys-mail.service") "the graphical session does not start the package's unit"}
      ${fail (bare.xdg.configFile ? "lys-mail/accounts.yaml") "no accounts still writes an accounts file"}
      ${fail (configured.xdg.dataFile."dbus-1/services/dev.stubbe.lys.MailClient1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.MailClient1.service") "the client's activation file is not the package's"}
      ${fail (configured.xdg.configFile."systemd/user/lys-mail-client.service".source != "${pkg}/lib/systemd/user/lys-mail-client.service") "the client's unit is not the package's"}
      ${fail (!lib.elem pkg configured.home.packages) "the client is not in home.packages"}
      ${fail (configured.xdg.mimeApps.defaultApplications."x-scheme-handler/mailto" != ["dev.stubbe.lys.mail.desktop"]) "the client is not the default mailto: handler"}
      grep -qxF 'accounts:' ${configured.xdg.configFile."lys-mail/accounts.yaml".source}
      grep -qF 'id: work' ${configured.xdg.configFile."lys-mail/accounts.yaml".source}
      if grep -qF 'oauth-clients' ${configured.xdg.configFile."lys-mail/accounts.yaml".source}; then echo 'no OAuth clients still writes oauth-clients' >&2; exit 1; fi
      grep -qxF 'oauth-clients:' ${signingIn.xdg.configFile."lys-mail/accounts.yaml".source}
      grep -qF 'client-id: 1234-abcd.apps.googleusercontent.com' ${signingIn.xdg.configFile."lys-mail/accounts.yaml".source}
      touch $out
    '';

    checks.nixos-module = pkgs.runCommand "lys-mail-nixos-module" {} ''
      ${fail (!lib.elem pkg nixos.services.dbus.packages) "lys-mail is not in services.dbus.packages"}
      ${fail (!lib.elem pkg nixos.environment.systemPackages) "the client is not in environment.systemPackages"}
      ${fail (!lib.elem pkg nixos.systemd.packages) "lys-mail is not in systemd.packages"}
      ${fail (!lib.elem "graphical-session.target" nixos.systemd.user.services.lys-mail.wantedBy) "the graphical session does not start lys-mail"}
      ${fail (nixos.xdg.mime.defaultApplications."x-scheme-handler/mailto" != "dev.stubbe.lys.mail.desktop") "the client is not the default mailto: handler"}
      touch $out
    '';
  };
}
