self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-calendar;
in {
  imports = [self.nixosModules.lys-accounts];

  options.services.lys-calendar = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    services.lys-accounts.enable = lib.mkDefault true;
    environment.systemPackages = [cfg.package];
    services.dbus.packages = [cfg.package];
    systemd.packages = [cfg.package];
  };
}
