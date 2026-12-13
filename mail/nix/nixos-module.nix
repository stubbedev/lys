self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-mail;
in {
  options.services.lys-mail = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [cfg.package];
    services.dbus.packages = [cfg.package];
    systemd.packages = [cfg.package];
    systemd.user.services.lys-mail.wantedBy = ["graphical-session.target"];
  };
}
