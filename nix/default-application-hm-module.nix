{
  self,
  name,
  description,
}: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.${name};
in {
  options.programs.${name} = {
    enable = lib.mkEnableOption "${name}, ${description}";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.${name};
      defaultText = lib.literalExpression "lys.packages.\${system}.${name}";
      description = "The ${name} package, whose desktop entry is installed.";
    };

    defaultApplication = lib.mkEnableOption "${name} as the default application for every MIME type its desktop entry declares";
  };

  config = lib.mkMerge [
    {
      assertions = [
        {
          assertion = cfg.defaultApplication -> cfg.enable;
          message = "programs.${name}.defaultApplication needs programs.${name}.enable";
        }
      ];
    }
    (lib.mkIf cfg.enable {
      home.packages = [cfg.package];
    })
    (lib.mkIf (cfg.enable && cfg.defaultApplication) {
      xdg.mimeApps = {
        enable = true;
        defaultApplicationPackages = [cfg.package];
      };
    })
  ];
}
