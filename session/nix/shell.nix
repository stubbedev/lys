{
  inputs,
  self,
  ...
}: {
  perSystem = {
    go,
    pkgs,
    ...
  }: {
    devShells.session = pkgs.mkShellNoCC ({
        packages = [
          go
          pkgs.dbus
          pkgs.git
          pkgs.golangci-lint
          pkgs.just
          "${inputs.lys-ci}"
        ];

        CGO_ENABLED = "0";
        GOTOOLCHAIN = "local";
        XKB_CONFIG_ROOT = "${pkgs.xkeyboard-config}/share/X11/xkb";
        XLOCALEDIR = "${pkgs.libX11}/share/X11/locale";
        FONTCONFIG_FILE = pkgs.makeFontsConf {
          fontDirectories = [pkgs.inter pkgs.jetbrains-mono pkgs.noto-fonts-color-emoji];
        };
      }
      // self.lib.atspiEnv pkgs);
  };
}
