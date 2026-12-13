{self, ...}: {
  flake = {
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-mail = import ./nixos-module.nix self;
    };

    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-mail = import ./hm-module.nix self;
    };
  };
}
