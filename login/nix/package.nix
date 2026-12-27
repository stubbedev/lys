{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: let
    # What the binaries dlopen through purego: both libpam, for
    # authentication and sessions, and lys-login what drawing loads through
    # lys-ui (libvulkan, libva).
    daemonLibs = [pkgs.pam];
    libs = daemonLibs ++ [pkgs.libva pkgs.vulkan-loader];
  in {
    packages.lys-login = lysGo.build {
      pname = "lys-login";

      subPackages = ["login/cmd/lys-login" "login/cmd/lys-login-daemon"];

      resources = ["login/resources/dev.stubbe.lys.login.policy"];

      ldflags = [
        "-s"
        "-w"
        "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${pkgs.xkeyboard-config}/share/X11/xkb"
      ];

      # The suite runs in `just check`: it needs a compositor and D-Bus.
      doCheck = false;

      nativeBuildInputs = [pkgs.makeWrapper];

      postInstall = ''
        install -Dm0644 login/resources/dev.stubbe.lys.login.policy $out/share/polkit-1/actions/dev.stubbe.lys.login.policy
        substituteInPlace $out/share/polkit-1/actions/dev.stubbe.lys.login.policy --replace-fail "/usr/bin/lys-login" "$out/bin/lys-login"
      '';

      postFixup = ''
        wrapProgram $out/bin/lys-login --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
        wrapProgram $out/bin/lys-login-daemon --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath daemonLibs}"
      '';

      passthru = {inherit libs;};

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the lys desktop's display manager, greeter and lock screen";
        homepage = "https://github.com/stubbedev/lys/tree/main/login";
        mainProgram = "lys-login";
        platforms = lib.platforms.linux;
      };
    };
  };
}
