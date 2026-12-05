{self, ...}: {
  flake = {
    nixosModules.lys-files = import ./nixos-module.nix self;

    homeModules.lys-files = import ../../nix/default-application-hm-module.nix {
      inherit self;
      name = "lys-files";
      description = "the lys desktop's file manager";
    };
  };
}
