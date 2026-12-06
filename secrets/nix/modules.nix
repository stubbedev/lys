{self, ...}: {
  flake = {
    # NixOS: `imports = [self.nixosModules.lys-secrets]; services.lys-secrets.enable = true;`
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-secrets = import ./nixos-module.nix self;
    };

    # home-manager: `imports = [lys.homeModules.lys-secrets]; services.lys-secrets.enable = true;`
    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-secrets = import ./hm-module.nix self;
    };
  };
}
