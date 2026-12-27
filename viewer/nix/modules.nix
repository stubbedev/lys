{self, ...}: {
  flake.homeModules = import ../../nix/keyed.nix "homeModules" {
    lys-viewer = import ../../nix/default-application-hm-module.nix {
      inherit self;
      name = "lys-viewer";
      description = "the lys desktop's viewer for pictures, videos, music and documents";
    };
  };
}
