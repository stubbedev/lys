self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-mail, the session's mail service (`dev.stubbe.lys.Mail1`): it syncs
    the accounts of `$XDG_CONFIG_HOME/lys-mail/accounts.yaml` over IMAP into
    a local store, with each password in the Secret Service, and is started
    with the graphical session or by D-Bus activation'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-mail;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-mail";
    description = "The lys-mail package, whose user unit and D-Bus activation file are installed.";
  };
}
