self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-agents, the coding agents of the desktop. systemd listens on their
    socket and starts lys-agentd, which owns the sessions, when a client such
    as `lys-agent` connects; and lys-agents, the Agents window, with its desktop
    entry and its D-Bus activation (`dev.stubbe.lys.AgentsClient1`)'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-agents;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-agents";
    description = "The lys-agents package, whose programs, user units, D-Bus activation file and desktop entry are installed.";
  };
}
