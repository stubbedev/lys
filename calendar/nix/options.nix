self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-calendar, the session's events, todos and reminders
    (`dev.stubbe.lys.Calendar1`): a calendar of its own, folders of `.ics`
    files, calendars on the web and those of the accounts. The session bus
    starts it when it is first asked for something, which lys-shell does as it
    starts'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-calendar;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-calendar";
    description = "The lys-calendar package, whose user unit and D-Bus activation file are installed.";
  };
}
