{self, ...}: {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-calendar = import ./nixos-module.nix self;
    };

    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-calendar = import ./hm-module.nix self;
    };
  };
}
