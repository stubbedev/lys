{self, ...}: {
  flake.nixosModules.lys-power = {
    key = "lys-power";
    imports = [(import ./nixos-module.nix self)];
  };
}
