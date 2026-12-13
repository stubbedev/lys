{
  pkgs,
  lysShell,
}: let
  launch = import ./launch.nix pkgs;
  python = pkgs.python3.withPackages (ps: [ps.pygobject3]);
  probe = pkgs.stdenvNoCC.mkDerivation {
    name = "lys-xembed-probe";
    dontUnpack = true;
    nativeBuildInputs = [pkgs.wrapGAppsHook3 pkgs.gobject-introspection];
    buildInputs = [pkgs.gtk3];
    installPhase = ''
      install -d "$out/bin"
      { echo '#!${python}/bin/python3'; cat ${./xembed-probe.py}; } > "$out/bin/lys-xembed-probe"
      chmod +x "$out/bin/lys-xembed-probe"
    '';
  };
  id = "lys-xembed-probe";
  activations = "/tmp/xembed-activations";
  pid = "/tmp/xembed-probe.pid";
  wallpaper = pkgs.runCommand "desktop.png" {nativeBuildInputs = [pkgs.imagemagick];} "magick -size 64x64 xc:'#1e1e2e' png24:$out";
in {
  name = "xembed-tray";
  outputs = ["Virtual-1" "Virtual-2"];
  backgroundOnly = false;
  home.".config/lys-shell/config.yaml" = builtins.toJSON {
    wallpaper = {
      inherit wallpaper;
      fit-mode = "fill";
    };
  };
  machineConfig = {
    imports = [lysShell];
    programs.lys-shell = {
      enable = true;
      systemd.enable = true;
    };
    fonts.packages = [pkgs.inter];
  };
  params = {
    inherit id activations pid;
    probe = launch "xembed-probe" "${pkgs.coreutils}/bin/env GDK_BACKEND=x11 ${probe}/bin/lys-xembed-probe ${id} ${activations} ${pid}";
    busctl = "${pkgs.systemd}/bin/busctl";
  };
  scripts = [./xwayland-lib.py ./xembed-tray.py];
}
