{self, ...}: {
  flake.homeModules = import ../../nix/keyed.nix "homeModules" {
    lys-mcp = import ./hm-module.nix self;
  };
}
