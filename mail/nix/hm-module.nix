self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-mail;
  unit = "${cfg.package}/lib/systemd/user/lys-mail.service";
  clientUnit = "${cfg.package}/lib/systemd/user/lys-mail-client.service";
  activation = "dbus-1/services/dev.stubbe.lys.Mail1.service";
  clientActivation = "dbus-1/services/dev.stubbe.lys.MailClient1.service";
  yaml = pkgs.formats.yaml {};
in {
  options.services.lys-mail =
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
          The accounts written to `$XDG_CONFIG_HOME/lys-mail/accounts.yaml`, as
          docs/mail/accounts.md describes them. Passwords are not set here:
          lys-mail reads each from the Secret Service. Empty leaves the file
          alone.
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
          The OAuth clients the accounts with `oauth` sign in through, written
          as `oauth-clients` beside `accounts`. lys registers none: each is a
          client you registered with the provider, as docs/mail/accounts.md
          describes.
        '';
      };
    };

  config = lib.mkIf cfg.enable {
    home.packages = [cfg.package];
    xdg.mimeApps.defaultApplications."x-scheme-handler/mailto" = lib.mkDefault ["dev.stubbe.lys.mail.desktop"];
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.dataFile.${clientActivation}.source = "${cfg.package}/share/${clientActivation}";
    xdg.configFile =
      {
        "systemd/user/lys-mail.service".source = unit;
        "systemd/user/lys-mail-client.service".source = clientUnit;
        "systemd/user/graphical-session.target.wants/lys-mail.service".source = unit;
      }
      // lib.optionalAttrs (cfg.accounts != []) {
        "lys-mail/accounts.yaml".source = yaml.generate "lys-mail-accounts.yaml" (
          {inherit (cfg) accounts;} // lib.optionalAttrs (cfg.oauthClients != {}) {oauth-clients = cfg.oauthClients;}
        );
      };
  };
}
