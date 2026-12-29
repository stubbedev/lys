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
    services.dbus.packages = [cfg.package];
    systemd.packages = [cfg.package];
  };
}
