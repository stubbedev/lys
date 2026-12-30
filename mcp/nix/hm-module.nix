self: {
  config,
  options,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.lys-mcp;
in {
  imports = [
    (lib.mkRemovedOptionModule ["programs" "lys-mcp" "settings"] ''
      The rules are in the shell's configuration, at programs.lys-shell.settings.mcp.
    '')
  ];

  options.programs.lys-mcp = {
    enable = lib.mkEnableOption "lys-mcp, the MCP server giving agents access to the lys desktop";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-mcp;
      defaultText = lib.literalExpression "lys.packages.\${system}.lys-mcp";
      description = "The lys-mcp package.";
    };
  };

  config = lib.mkIf cfg.enable (lib.mkMerge [
    {home.packages = [cfg.package];}
    (lib.mkIf (options.programs ? mcp && (options.programs.mcp ? servers)) {
      programs.mcp.enable = lib.mkDefault true;
      programs.mcp.servers.lys-mcp = {
        command = "${cfg.package}/bin/lys-mcp";
      };
    })
  ]);
}
