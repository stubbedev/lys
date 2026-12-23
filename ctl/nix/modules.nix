{self, ...}: let
  module = install: {
    config,
    lib,
    pkgs,
    ...
  }: let
    cfg = config.programs.lys-ctl;
    rofi = pkgs.linkFarm "lys-ctl-rofi" {"bin/rofi" = lib.getExe cfg.package;};
  in {
    options.programs.lys-ctl = {
      enable = lib.mkEnableOption "lysctl, the command line of the lys desktop, with its completions and its manual page";

      package = lib.mkOption {
        type = lib.types.package;
        default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-ctl;
        defaultText = lib.literalExpression "lys.packages.\${system}.lys-ctl";
        description = "The lys-ctl package.";
      };

      rofi = lib.mkEnableOption "a rofi command that is lysctl's launcher, for scripts that call rofi. It takes the place of an installed rofi's own command";
    };

    config = lib.mkIf cfg.enable (install ([cfg.package] ++ lib.optional cfg.rofi (lib.hiPrio rofi)));
  };
in {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-ctl = module (packages: {environment.systemPackages = packages;});
    };
    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-ctl = module (packages: {home.packages = packages;});
    };
  };
}
