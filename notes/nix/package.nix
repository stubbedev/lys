{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-notes = lysGo.build {
      pname = "lys-notes";

      subPackages = ["notes/cmd/lys-notes"];

      resources = ["notes/resources"];

      ldflags = ["-s" "-w"];

      doCheck = false;

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute notes/resources/lys-notes.service $out/lib/systemd/user/lys-notes.service \
          --replace-fail /usr/bin/lys-notes "$out/bin/lys-notes"
        substitute notes/resources/dev.stubbe.lys.Notes1.service $out/share/dbus-1/services/dev.stubbe.lys.Notes1.service \
          --replace-fail /usr/bin/lys-notes "$out/bin/lys-notes"
      '';

      doInstallCheck = true;
      installCheckPhase = ''
        runHook preInstallCheck
        export HOME=$TMPDIR
        $out/bin/lys-notes --version | grep -qxF "lys-notes $version"
        status=0
        $out/bin/lys-notes unexpected > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-notes with an argument exited $status, want 2" >&2
          exit 1
        fi
        runHook postInstallCheck
      '';

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the notes of the lys desktop";
        homepage = "https://github.com/stubbedev/lys/tree/main/notes";
        mainProgram = "lys-notes";
        platforms = lib.platforms.linux;
      };
    };
  };
}
