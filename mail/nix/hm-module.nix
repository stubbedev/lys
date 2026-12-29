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
in {
  imports =
    [self.homeModules.lys-accounts self.homeModules.lys-contacts]
    ++ map (option: lib.mkRenamedOptionModule ["services" "lys-mail" option] ["services" "lys-accounts" option]) ["accounts" "oauthClients"];

  options.services.lys-mail = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    services.lys-accounts.enable = lib.mkDefault true;
    services.lys-contacts.enable = lib.mkDefault true;
    home.packages = [cfg.package];
    xdg.mimeApps.defaultApplications."x-scheme-handler/mailto" = lib.mkDefault ["dev.stubbe.lys.mail.desktop"];
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.dataFile.${clientActivation}.source = "${cfg.package}/share/${clientActivation}";
    xdg.configFile = {
      "systemd/user/lys-mail.service".source = unit;
      "systemd/user/lys-mail-client.service".source = clientUnit;
      "systemd/user/graphical-session.target.wants/lys-mail.service".source = unit;
    };
  };
}
