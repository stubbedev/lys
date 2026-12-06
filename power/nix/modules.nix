{self, ...}: {
  flake.nixosModules = import ../../nix/keyed.nix "nixosModules" {
    lys-power = import ./nixos-module.nix self;
  };
}
