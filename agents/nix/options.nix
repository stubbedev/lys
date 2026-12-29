self: {
  lib,
  pkgs,
  ...
}: {
  enable = lib.mkEnableOption ''
    lys-agents, the coding agents of the desktop. systemd listens on their
    socket and starts lys-agentd, which owns the sessions, when a client such
    as `lys-agent` connects'';

  package = lib.mkOption {
    type = lib.types.package;
    default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-agents;
    defaultText = lib.literalExpression "lys.packages.\${system}.lys-agents";
    description = "The lys-agents package, whose programs and user units are installed.";
  };
}
