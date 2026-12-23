{self, ...}: let
  module = install: {
    config,
    lib,
    pkgs,
    ...
  }: let
    cfg = config.programs.lys-ctl;
  in {
    options.programs.lys-ctl = {
      enable = lib.mkEnableOption "lysctl, the command line of the lys desktop, with its completions and its manual page";

      package = lib.mkOption {
        type = lib.types.package;
        default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-ctl;
        defaultText = lib.literalExpression "lys.packages.\${system}.lys-ctl";
        description = "The lys-ctl package.";
      };
    };

    config = lib.mkIf cfg.enable (install cfg.package);
  };
in {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-ctl = module (package: {environment.systemPackages = [package];});
    };
    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-ctl = module (package: {home.packages = [package];});
    };
  };
}
