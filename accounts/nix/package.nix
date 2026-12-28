{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-accounts = lysGo.build {
      pname = "lys-accounts";

      subPackages = ["accounts/cmd/lys-accounts"];

      resources = ["accounts/resources"];

      ldflags = ["-s" "-w"];

      doCheck = false;

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute accounts/resources/lys-accounts.service $out/lib/systemd/user/lys-accounts.service \
          --replace-fail /usr/bin/lys-accounts "$out/bin/lys-accounts${lib.concatMapStrings (dir: " --programs ${dir}") (import ./programs.nix)}"
        substitute accounts/resources/dev.stubbe.lys.Accounts1.service $out/share/dbus-1/services/dev.stubbe.lys.Accounts1.service \
          --replace-fail /usr/bin/lys-accounts "$out/bin/lys-accounts"
      '';

      doInstallCheck = true;
      installCheckPhase = ''
        runHook preInstallCheck
        export HOME=$TMPDIR
        $out/bin/lys-accounts --version | grep -qxF "lys-accounts $version"
        status=0
        $out/bin/lys-accounts unexpected > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-accounts with an argument exited $status, want 2" >&2
          exit 1
        fi
        runHook postInstallCheck
      '';

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the accounts of the lys desktop";
        homepage = "https://github.com/stubbedev/lys/tree/main/accounts";
        mainProgram = "lys-accounts";
        platforms = lib.platforms.linux;
      };
    };
  };
}
