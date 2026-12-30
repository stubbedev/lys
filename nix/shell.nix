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
    withoutContext = builtins.unsafeDiscardStringContext;
    cgoShellHook = withoutContext (self.lib.cgoShellHook pkgs);
    compiling = lib.filter (name: self'.devShells.${name}.stdenv.hasCC) (lib.attrNames self'.devShells);
    lackingCgoShellHook = lib.filter (name: !lib.hasInfix cgoShellHook (withoutContext (self'.devShells.${name}.shellHook or ""))) compiling;
  in {
    apps.vendor-hash = {
      type = "app";
      program = "${../ci/tools}/bin/vendor-hash";
      meta.description = "Set the vendorHash in a Nix file to the hash its vendor derivation reports";
    };
    checks.repository-cgo-shells =
      if lackingCgoShellHook != []
      then throw "repository-cgo-shells: the dev shells of ${toString lackingCgoShellHook} have a C compiler but lack nix/cgo-shell-hook.nix's shellHook (self.lib.cgoShellHook), so the go command keys its cgo cache entries on a bare compiler name and reuses objects that load a C library the shell no longer has"
      else pkgs.writeText "repository-cgo-shells" (lib.concatLines compiling);
    checks.repository-gpu-test-shells =
      if lackingGpuTestEnv != []
      then throw "repository-gpu-test-shells: the dev shells of ${toString lackingGpuTestEnv}, whose tests reach lib/gputest, lack lib/nix/gpu-drivers.nix's testEnv (${toString (lib.attrNames gpuTestEnv)})"
      else pkgs.writeText "repository-gpu-test-shells" (lib.concatLines gpuTesting);
    devShells.default = pkgs.mkShell {
      inputsFrom = map (c: self'.devShells.${c}) ["lib" "ui" "desktop" "wm" "shell" "login" "settings" "viewer" "files" "polkit" "power" "secrets" "accounts" "calendar" "contacts" "notes" "agents" "mail" "splash" "mcp" "ctl"];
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
