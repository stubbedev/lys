{self, ...}: {
  flake.homeModules = import ../../nix/keyed.nix "homeModules" {
    lys-polkit = import ./hm-module.nix self;
  };
}
