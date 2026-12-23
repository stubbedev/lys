self: {
  config,
  options,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.lys-mcp;
  yaml = pkgs.formats.yaml {};
in {
  options.programs.lys-mcp = {
    enable = lib.mkEnableOption "lys-mcp, the MCP server giving agents access to the lys desktop";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-mcp;
      defaultText = lib.literalExpression "lys.packages.\${system}.lys-mcp";
      description = "The lys-mcp package.";
    };

    settings = lib.mkOption {
      inherit (yaml) type;
      default = {};
      example = lib.literalExpression ''
        {
          deny = {
            groups = [ "secret" "vault" ];
            tools = [ "mail.delete" "session_shutdown" ];
          };
          mail.accounts.deny = [ "private" ];
          files.paths.deny = [ "~/.ssh" "~/.gnupg" ];
          confirm = [ "mail.send" "mail.delete" "files.trash" "session_*" "wifi_*" ];
        }
      '';
      description = ''
        The mcp section written to $XDG_CONFIG_HOME/lys-mcp/config.yaml:
        denied groups, tools, accounts, folders, paths and apps, and the
        tools that ask the shell confirmation dialog before running.
      '';
    };
  };

  config = lib.mkIf cfg.enable (lib.mkMerge [
    { home.packages = [cfg.package]; }
    (lib.mkIf (cfg.settings != {}) {
      xdg.configFile."lys-mcp/config.yaml".source = yaml.generate "lys-mcp-config.yaml" {mcp = cfg.settings;};
    })
    (lib.mkIf (options.programs ? mcp && (options.programs.mcp ? servers)) {
      programs.mcp.enable = lib.mkDefault true;
      programs.mcp.servers.lys-mcp = {
        command = "${cfg.package}/bin/lys-mcp";
      };
    })
  ]);
}
