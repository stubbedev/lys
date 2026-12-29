self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-contacts, the session's contacts (`dev.stubbe.lys.Contacts1`): an address book of
    its own, folders of `.vcf` files and those of the accounts. Mail, Calendar
    and the launcher name and complete people by it. The session bus starts it
    when it is first asked for something'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-contacts;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-contacts";
    description = "The lys-contacts package, whose user unit and D-Bus activation file are installed.";
  };
}
