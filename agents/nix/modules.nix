{self, ...}: {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-agents = import ./nixos-module.nix self;
    };

    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-agents = import ./hm-module.nix self;
    };
  };
}
