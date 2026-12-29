self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-agents;
in {
  options.services.lys-agents = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    environment.systemPackages = [cfg.package];
    services.dbus.packages = [cfg.package];
    systemd.packages = [cfg.package];
    systemd.user.sockets.lys-agentd.wantedBy = ["sockets.target"];
  };
}
