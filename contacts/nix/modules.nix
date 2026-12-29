{self, ...}: {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-contacts = import ./nixos-module.nix self;
    };

    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-contacts = import ./hm-module.nix self;
    };
  };
}
