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
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-accounts;
    home = settings:
      (inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules = [
          self.homeModules.lys-accounts
          {
            home = {
              username = "u";
              homeDirectory = "/home/u";
              stateVersion = "25.11";
            };
            services.lys-accounts = {enable = true;} // settings;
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
          provider = "google";
        }
      ];
      oauthClients.google.client-id = "1234-abcd.apps.googleusercontent.com";
    };
    bare = home {};
    nixos =
      (inputs.nixpkgs.lib.nixosSystem {
        inherit (pkgs.stdenv.hostPlatform) system;
        modules = [
          self.nixosModules.lys-accounts
          {
            services.lys-accounts.enable = true;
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
    checks.package = pkgs.runCommand "lys-accounts-package" {} ''
      test -x ${pkg}/bin/lys-accounts
      grep -qxF 'ExecStart=${pkg}/bin/lys-accounts --programs /run/current-system/sw/bin --programs /etc/profiles/per-user/%u/bin' ${pkg}/lib/systemd/user/lys-accounts.service
      grep -qxF 'BusName=dev.stubbe.lys.Accounts1' ${pkg}/lib/systemd/user/lys-accounts.service
      if grep -q '^WantedBy=' ${pkg}/lib/systemd/user/lys-accounts.service; then echo 'lys-accounts.service is installed into a target; only D-Bus starts it' >&2; exit 1; fi
      grep -qxF 'Exec=${pkg}/bin/lys-accounts' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Accounts1.service
      grep -qxF 'SystemdService=lys-accounts.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.Accounts1.service
      touch $out
    '';

    checks.hm-module = pkgs.runCommand "lys-accounts-hm-module" {} ''
      ${fail (configured.xdg.dataFile."dbus-1/services/dev.stubbe.lys.Accounts1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.Accounts1.service") "the activation file is not the package's"}
      ${fail (configured.xdg.configFile."systemd/user/lys-accounts.service".source != "${pkg}/lib/systemd/user/lys-accounts.service") "the unit is not the package's"}
      grep -qxF 'ExecStart=${pkg}/bin/lys-accounts --programs /run/current-system/sw/bin --programs /etc/profiles/per-user/%u/bin --programs /home/u/.nix-profile/bin' ${pkgs.writeText "programs.conf" bare.xdg.configFile."systemd/user/lys-accounts.service.d/programs.conf".text}
      ${fail (bare.xdg.configFile ? "lys/accounts.yaml") "no accounts still writes an accounts file"}
      ${fail (bare.xdg.configFile ? "lys-mail/accounts.yaml") "no accounts still writes Mail's former accounts file"}
      ${fail (configured.xdg.configFile."lys-mail/accounts.yaml".source != configured.xdg.configFile."lys/accounts.yaml".source) "Mail's former accounts file is not the accounts file"}
      grep -qxF 'accounts:' ${configured.xdg.configFile."lys/accounts.yaml".source}
      grep -qF 'id: work' ${configured.xdg.configFile."lys/accounts.yaml".source}
      if grep -qF 'oauth-clients' ${configured.xdg.configFile."lys/accounts.yaml".source}; then echo 'no OAuth clients still writes oauth-clients' >&2; exit 1; fi
      grep -qxF 'oauth-clients:' ${signingIn.xdg.configFile."lys/accounts.yaml".source}
      grep -qF 'client-id: 1234-abcd.apps.googleusercontent.com' ${signingIn.xdg.configFile."lys/accounts.yaml".source}
      touch $out
    '';

    checks.nixos-module = pkgs.runCommand "lys-accounts-nixos-module" {} ''
      ${fail (!lib.elem pkg nixos.services.dbus.packages) "lys-accounts is not in services.dbus.packages"}
      ${fail (!lib.elem pkg nixos.systemd.packages) "lys-accounts is not in systemd.packages"}
      touch $out
    '';
  };
}
