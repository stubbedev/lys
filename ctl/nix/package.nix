{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: {
    packages.lys-ctl = lysGo.build {
      pname = "lys-ctl";
      subPackages = ["ctl/cmd/lysctl"];
      ldflags = ["-s" "-w"];
      doCheck = false;

      completions.lysctl = "completion";
      postInstall = lib.optionalString (pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform) ''
        $out/bin/lysctl man > lysctl.1
        installManPage lysctl.1
      '';

      doInstallCheck = true;
      installCheckPhase = ''
        runHook preInstallCheck
        $out/bin/lysctl --version | grep -qxF "lysctl version $version"
        grep -qF '.TH "LYSCTL"' <(gzip -dc $out/share/man/man1/lysctl.1.gz)
        status=0
        DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent $out/bin/lysctl audio status > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 3 ]; then
          echo "lysctl audio status without a session bus exited $status, want 3" >&2
          exit 1
        fi
        runHook postInstallCheck
      '';

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the lys desktop's command line";
        homepage = "https://github.com/stubbedev/lys/tree/main/ctl";
        mainProgram = "lysctl";
        platforms = lib.platforms.linux;
      };
    };
  };
}
