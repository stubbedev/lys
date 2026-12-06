{self, ...}: {
  flake = {
    # NixOS: `imports = [self.nixosModules.lys-login]; programs.lys-login.greeter.enable = true;`
    nixosModules = import ../../nix/keyed.nix "nixosModules" {
      lys-login = import ./nixos-module.nix self;
    };

    # home-manager: `imports = [lys.homeModules.lys-login];`
    homeModules = import ../../nix/keyed.nix "homeModules" {
      lys-login = import ./hm-module.nix self;
    };
  };
}
