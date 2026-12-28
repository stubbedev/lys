self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-accounts, the session's accounts (`dev.stubbe.lys.Accounts1`): it owns
    `$XDG_CONFIG_HOME/lys/accounts.yaml`, the accounts' passwords in the
    Secret Service and their sign-ins, for Mail, the calendars, the contacts
    and the todos. The session bus starts it when it is first asked for
    something'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-accounts;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-accounts";
    description = "The lys-accounts package, whose user unit and D-Bus activation file are installed.";
  };
}
