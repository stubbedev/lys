self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-mail, the session's mail service (`dev.stubbe.lys.Mail1`): it syncs
    the accounts of `$XDG_CONFIG_HOME/lys-mail/accounts.yaml` over IMAP into
    a local store, with each password in the Secret Service, and is started
    with the graphical session or by D-Bus activation; and lys-mail-client,
    the mail client, with its desktop entry and its own D-Bus activation
    (`dev.stubbe.lys.MailClient1`)'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-mail;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-mail";
    description = "The lys-mail package, whose user unit, D-Bus activation files, client and desktop entry are installed.";
  };
}
