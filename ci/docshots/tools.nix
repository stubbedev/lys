# What the sandbox of run.sh holds besides lys itself.
{pkgs}:
pkgs.buildEnv {
  name = "docshots-tools";
  ignoreCollisions = true;
  paths = [
    (pkgs.python3.withPackages (python: [python.python-dbusmock python.pygobject3 python.pillow]))
    pkgs.adwaita-icon-theme
    pkgs.bash
    pkgs.bubblewrap
    pkgs.coreutils
    pkgs.dbus
    pkgs.findutils
    pkgs.foot
    pkgs.glib.out
    pkgs.glibcLocales
    pkgs.gnugrep
    pkgs.grim
    pkgs.hicolor-icon-theme
    pkgs.inter
    pkgs.jetbrains-mono
    pkgs.neovim
    pkgs.noto-fonts-color-emoji
    pkgs.shared-mime-info
    pkgs.wl-clipboard
    pkgs.wtype
    pkgs.xkeyboard_config
  ];
}
