{self, ...}: {
  perSystem = {
    buildGoModule,
    lib,
    lysGo,
    pkgs,
    self',
    ...
  }: let
    withPinnedGo = pkg:
      pkg.override (lib.mapAttrs (_: _: buildGoModule)
        (lib.filterAttrs (name: _: lib.match "buildGo.*Module" name != null)
          (lib.functionArgs pkg.override)));
    gpuTestEnv = (self.lib.gpuDriverEnv pkgs).testEnv;
    gpuTesting = lysGo.componentsImporting "lib/gputest";
    lackingGpuTestEnv = lib.filter (c: lib.any (name: (self'.devShells.${c}.${name} or null) != gpuTestEnv.${name}) (lib.attrNames gpuTestEnv)) gpuTesting;
  in {
    checks.repository-gpu-test-shells =
      if lackingGpuTestEnv != []
      then throw "repository-gpu-test-shells: the dev shells of ${toString lackingGpuTestEnv}, whose tests reach lib/gputest, lack lib/nix/gpu-drivers.nix's testEnv (${toString (lib.attrNames gpuTestEnv)})"
      else pkgs.writeText "repository-gpu-test-shells" (lib.concatLines gpuTesting);
    devShells.default = pkgs.mkShell {
      inputsFrom = map (c: self'.devShells.${c}) ["lib" "ui" "desktop" "wm" "shell" "login" "settings" "viewer" "files" "polkit" "power" "secrets" "splash"];
      packages = map withPinnedGo [
        pkgs.gopls
        pkgs.delve
        pkgs.gotools
        pkgs.gomodifytags
        pkgs.impl
        pkgs.go-tools
        pkgs.gotests
        pkgs.iferr
      ];
      env = import ../wm/nix/test-env.nix pkgs;
    };
    formatter = pkgs.alejandra;
  };
}
