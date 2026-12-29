self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-notes, the session's notes (`dev.stubbe.lys.Notes1`): plain Markdown
    files in a folder, with an index of them and the versions they had. The
    session bus starts it when it is first asked for something'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-notes;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-notes";
    description = "The lys-notes package, whose user unit and D-Bus activation file are installed.";
  };
}
