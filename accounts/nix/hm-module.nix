self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-accounts;
  activation = "dbus-1/services/dev.stubbe.lys.Accounts1.service";
  yaml = pkgs.formats.yaml {};
  accountsFile = yaml.generate "lys-accounts.yaml" (
    {inherit (cfg) accounts;} // lib.optionalAttrs (cfg.oauthClients != {}) {oauth-clients = cfg.oauthClients;}
  );
  programs = lib.unique (import ./programs.nix ++ [(lib.replaceStrings ["/etc/profiles/per-user/${config.home.username}/"] ["/etc/profiles/per-user/%u/"] "${config.home.profileDirectory}/bin")]);
in {
  options.services.lys-accounts =
    import ./options.nix self {inherit lib pkgs;}
    // {
      accounts = lib.mkOption {
        inherit (yaml) type;
        default = [];
        example = lib.literalExpression ''
          [{
            id = "work";
            identity.address = "ada@example.org";
            imap.host = "imap.example.org";
            smtp.host = "smtp.example.org";
          }]
        '';
        description = ''
          The accounts written to `$XDG_CONFIG_HOME/lys/accounts.yaml`, as
          docs/accounts/file.md describes them. An account is used for mail
          unless its `services` say otherwise. Passwords are not set here:
          lys-accounts reads each from the Secret Service. The file is a link
          into the store then, so accounts are changed here alone. Empty
          leaves the file to lys-accounts.
        '';
      };
      oauthClients = lib.mkOption {
        inherit (yaml) type;
        default = {};
        example = lib.literalExpression ''
          {
            google.client-id = "1234-abcd.apps.googleusercontent.com";
            microsoft.client-id = "00000000-0000-0000-0000-000000000000";
          }
        '';
        description = ''
          The OAuth clients the accounts of a `provider` sign in through, written
          as `oauth-clients` beside `accounts`. lys registers none: each is a
          client you registered with the provider, as docs/accounts/index.md
          describes.
        '';
      };
    };

  config = lib.mkIf cfg.enable {
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.configFile =
      {
        "systemd/user/lys-accounts.service".source = "${cfg.package}/lib/systemd/user/lys-accounts.service";
        "systemd/user/lys-accounts.service.d/programs.conf".text = ''
          [Service]
          ExecStart=
          ExecStart=${cfg.package}/bin/lys-accounts ${toString (map (dir: "--programs ${dir}") programs)}
        '';
      }
      // lib.optionalAttrs (cfg.accounts != []) {
        "lys/accounts.yaml".source = accountsFile;
        # A lys-mail of 0.5.6 or older that runs during the switch deletes its
        # mail when this path goes.
        "lys-mail/accounts.yaml".source = accountsFile;
      };
  };
}
