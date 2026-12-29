self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-agents;
  units = "${cfg.package}/lib/systemd/user";
in {
  options.services.lys-agents = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    home.packages = [cfg.package];
    xdg.configFile = {
      "systemd/user/lys-agentd.service".source = "${units}/lys-agentd.service";
      "systemd/user/lys-agentd.socket".source = "${units}/lys-agentd.socket";
      "systemd/user/sockets.target.wants/lys-agentd.socket".source = "${units}/lys-agentd.socket";
    };
  };
}
