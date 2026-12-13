self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-mail;
  unit = "${cfg.package}/lib/systemd/user/lys-mail.service";
  activation = "dbus-1/services/dev.stubbe.lys.Mail1.service";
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
          docs/mail/configuration.md describes them. Passwords are not set
          here: lys-mail reads each from the Secret Service. Empty leaves the
          file alone.
        '';
      };
    };

  config = lib.mkIf cfg.enable {
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.configFile =
      {
        "systemd/user/lys-mail.service".source = unit;
        "systemd/user/graphical-session.target.wants/lys-mail.service".source = unit;
      }
      // lib.optionalAttrs (cfg.accounts != []) {
        "lys-mail/accounts.yaml".source = yaml.generate "lys-mail-accounts.yaml" {inherit (cfg) accounts;};
      };
  };
}
