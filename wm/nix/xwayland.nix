pkgs: let
  launch = import ./launch.nix pkgs;
  checker = import ./c-program.nix pkgs {
    name = "x-checker";
    source = ./x-checker.c;
    libraries = [pkgs.libxcb];
    modules = ["xcb"];
  };
  drawnProperty = "_LYS_CHECKER_DRAWN";
  launcher = name: launch name "${checker}/bin/x-checker ${name} ${drawnProperty}";
in {
  name = "xwayland";
  outputs = ["Virtual-1" "Virtual-2"];
  lysWMConfig = ''
    outputs:
      - {match: Virtual-1, scale: 1.5}
      - {match: Virtual-2, scale: 1}
  '';
  machineConfig.environment.systemPackages = [pkgs.xwininfo pkgs.xdotool];
  params = {
    xwindows = import ./xwindows.nix pkgs;
    wlrctl = pkgs.lib.getExe pkgs.wlrctl;
    xprop = "${pkgs.xprop}/bin/xprop";
    inherit drawnProperty;
    heads = {
      Virtual-1 = "gpu0";
      Virtual-2 = "gpu1";
    };
    launchers = {
      Virtual-1 = launcher "checker-hidpi";
      Virtual-2 = launcher "checker-plain";
    };
  };
  scripts = [./xwayland-lib.py ./xwayland.py];
}
