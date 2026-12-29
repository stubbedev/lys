self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-contacts;
  activation = "dbus-1/services/dev.stubbe.lys.Contacts1.service";
  clientActivation = "dbus-1/services/dev.stubbe.lys.ContactsClient1.service";
in {
  imports = [self.homeModules.lys-accounts];

  options.services.lys-contacts = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    services.lys-accounts.enable = lib.mkDefault true;
    home.packages = [cfg.package];
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.dataFile.${clientActivation}.source = "${cfg.package}/share/${clientActivation}";
    xdg.configFile."systemd/user/lys-contacts.service".source = "${cfg.package}/lib/systemd/user/lys-contacts.service";
    xdg.configFile."systemd/user/lys-contacts-client.service".source = "${cfg.package}/lib/systemd/user/lys-contacts-client.service";
  };
}
