self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-notes;
in {
  options.services.lys-notes = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [cfg.package];
    services.dbus.packages = [cfg.package];
    systemd.packages = [cfg.package];
  };
}
