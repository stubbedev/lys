self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-mail;
in {
  imports = [self.nixosModules.lys-accounts self.nixosModules.lys-contacts];

  options.services.lys-mail = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    services.lys-accounts.enable = lib.mkDefault true;
    services.lys-contacts.enable = lib.mkDefault true;
    environment.systemPackages = [cfg.package];
    services.dbus.packages = [cfg.package];
    systemd.packages = [cfg.package];
    systemd.user.services.lys-mail.wantedBy = ["graphical-session.target"];
    xdg.mime.defaultApplications."x-scheme-handler/mailto" = lib.mkDefault "dev.stubbe.lys.mail.desktop";
  };
}
