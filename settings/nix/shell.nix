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
    devShells.settings = pkgs.mkShell ({
        inputsFrom = [self'.packages.lys-settings];

        shellHook = self.lib.cgoShellHook pkgs;

        packages = with pkgs; [
          gopls
          golangci-lint
          gofumpt
          delve
          strace
          just
          git
          gh
          "${inputs.lys-ci}"
          fontconfig
          inter
          jetbrains-mono
          wtype
          dbus
        ];

        LD_LIBRARY_PATH = lib.makeLibraryPath (self'.packages.lys-settings.libs ++ [pkgs.pam]);
        LYS_SETTINGS_TEST_PWQUALITY = "${pkgs.libpwquality.lib}/lib/security/pam_pwquality.so";
        XKB_CONFIG_ROOT = "${pkgs.xkeyboard-config}/share/X11/xkb";
        XLOCALEDIR = "${pkgs.libX11}/share/X11/locale";
        FONTCONFIG_FILE = pkgs.makeFontsConf {
          fontDirectories = with pkgs; [inter jetbrains-mono dejavu_fonts];
        };

        CGO_ENABLED = "0";
        GOTOOLCHAIN = "local";
        LYS_DIST_GO = "${self'.packages.dist-go}/bin/go";
      }
      // (self.lib.gpuDriverEnv pkgs).testEnv);
  };
}
