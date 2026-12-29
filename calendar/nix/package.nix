{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-calendar = lysGo.build {
      pname = "lys-calendar";

      subPackages = ["calendar/cmd/lys-calendar"];

      resources = ["calendar/resources"];

      ldflags = ["-s" "-w"];

      doCheck = false;

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute calendar/resources/lys-calendar.service $out/lib/systemd/user/lys-calendar.service \
          --replace-fail /usr/bin/lys-calendar "$out/bin/lys-calendar"
        substitute calendar/resources/dev.stubbe.lys.Calendar1.service $out/share/dbus-1/services/dev.stubbe.lys.Calendar1.service \
          --replace-fail /usr/bin/lys-calendar "$out/bin/lys-calendar"
      '';

      doInstallCheck = true;
      installCheckPhase = ''
        runHook preInstallCheck
        export HOME=$TMPDIR
        $out/bin/lys-calendar --version | grep -qxF "lys-calendar $version"
        status=0
        $out/bin/lys-calendar unexpected > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-calendar with an argument exited $status, want 2" >&2
          exit 1
        fi
        runHook postInstallCheck
      '';

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the calendars, todos and reminders of the lys desktop";
        homepage = "https://github.com/stubbedev/lys/tree/main/calendar";
        mainProgram = "lys-calendar";
        platforms = lib.platforms.linux;
      };
    };
  };
}
