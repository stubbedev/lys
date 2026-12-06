{self, ...}: {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-files = import ./nixos-module.nix self;
    };

    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-files = import ../../nix/default-application-hm-module.nix {
        inherit self;
        name = "lys-files";
        description = "the lys desktop's file manager";
      };
    };
  };
}
