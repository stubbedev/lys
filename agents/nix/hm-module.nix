self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-agents;
  activation = "dbus-1/services/dev.stubbe.lys.AgentsClient1.service";
  units = "${cfg.package}/lib/systemd/user";
in {
  options.services.lys-agents = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    home.packages = [cfg.package];
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.configFile = {
      "systemd/user/lys-agents.service".source = "${units}/lys-agents.service";
      "systemd/user/lys-agentd.service".source = "${units}/lys-agentd.service";
      "systemd/user/lys-agentd.socket".source = "${units}/lys-agentd.socket";
      "systemd/user/sockets.target.wants/lys-agentd.socket".source = "${units}/lys-agentd.socket";
    };
  };
}
