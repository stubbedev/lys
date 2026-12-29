{
  inputs,
  self,
  ...
}: {
  perSystem = {
    lib,
    pkgs,
    self',
    ...
  }: {
    devShells.agents = pkgs.mkShell ({
        inputsFrom = [self'.packages.lys-agents];

        shellHook = self.lib.cgoShellHook pkgs;

        packages = with pkgs; [
          gopls
          dbus
          diffutils
          fd
          file
          gawk
          ripgrep
          tree
          util-linux
          golangci-lint
          delve
          just
          git
          gh
          "${inputs.lys-ci}"
          desktop-file-utils
        ];

        LD_LIBRARY_PATH = lib.makeLibraryPath self'.packages.lys-agents.libs;
        XKB_CONFIG_ROOT = "${pkgs.xkeyboard-config}/share/X11/xkb";
        XLOCALEDIR = "${pkgs.libX11}/share/X11/locale";
        CGO_ENABLED = "0";
        GOTOOLCHAIN = "local";
        LYS_DIST_GO = "${self'.packages.dist-go}/bin/go";
      }
      // (self.lib.gpuDriverEnv pkgs).testEnv);
  };
}
