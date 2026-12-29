self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-calendar;
  activation = "dbus-1/services/dev.stubbe.lys.Calendar1.service";
  clientActivation = "dbus-1/services/dev.stubbe.lys.CalendarClient1.service";
  opens = lib.genAttrs ["text/calendar" "x-scheme-handler/webcal"] (_: lib.mkDefault ["dev.stubbe.lys.calendar.desktop"]);
in {
  imports = [self.homeModules.lys-accounts];

  options.services.lys-calendar = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    services.lys-accounts.enable = lib.mkDefault true;
    home.packages = [cfg.package];
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.dataFile.${clientActivation}.source = "${cfg.package}/share/${clientActivation}";
    xdg.mimeApps.defaultApplications = opens;
    xdg.configFile."systemd/user/lys-calendar.service".source = "${cfg.package}/lib/systemd/user/lys-calendar.service";
    xdg.configFile."systemd/user/lys-calendar-client.service".source = "${cfg.package}/lib/systemd/user/lys-calendar-client.service";
  };
}
