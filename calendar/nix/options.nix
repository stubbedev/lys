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
    starts; and lys-calendar-client, the Calendar window, with its desktop entry
    and its own D-Bus activation (`dev.stubbe.lys.CalendarClient1`), which opens
    `.ics` files and `webcal:` addresses'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-calendar;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-calendar";
    description = "The lys-calendar package, whose user units, D-Bus activation files, window and desktop entry are installed.";
  };
}
