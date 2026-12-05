{
  self,
  inputs,
  ...
}: {
  perSystem = {
    lib,
    pkgs,
    ...
  }: {
    checks.lys-viewer-hm-module = import ../../nix/default-application-check.nix {
      inherit inputs lib pkgs;
      module = self.homeModules.lys-viewer;
      name = "lys-viewer";
      package = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-viewer;
    };
  };
}
