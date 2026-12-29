{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: let
    libs = with pkgs; [libva vulkan-loader];
  in {
    packages.lys-calendar = lysGo.build {
      pname = "lys-calendar";

      subPackages = ["calendar/cmd/lys-calendar" "calendar/cmd/lys-calendar-client"];

      goPackages = ["desktop/cmd/install-icons"];

      resources = ["calendar/resources"];

      ldflags = [
        "-s"
        "-w"
        "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${pkgs.xkeyboard-config}/share/X11/xkb"
      ];

      doCheck = false;

      nativeBuildInputs = [pkgs.makeWrapper];

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute calendar/resources/lys-calendar.service $out/lib/systemd/user/lys-calendar.service \
          --replace-fail /usr/bin/lys-calendar "$out/bin/lys-calendar"
        substitute calendar/resources/dev.stubbe.lys.Calendar1.service $out/share/dbus-1/services/dev.stubbe.lys.Calendar1.service \
          --replace-fail /usr/bin/lys-calendar "$out/bin/lys-calendar"
        substitute calendar/resources/lys-calendar-client.service $out/lib/systemd/user/lys-calendar-client.service \
          --replace-fail /usr/bin/lys-calendar-client "$out/bin/lys-calendar-client"
        substitute calendar/resources/dev.stubbe.lys.CalendarClient1.service $out/share/dbus-1/services/dev.stubbe.lys.CalendarClient1.service \
          --replace-fail /usr/bin/lys-calendar-client "$out/bin/lys-calendar-client"
        install -Dm0644 calendar/resources/dev.stubbe.lys.calendar.desktop -t $out/share/applications
        install -Dm0644 calendar/resources/lys-calendar-client.svg -t $out/share/icons/hicolor/scalable/apps
        go tool install-icons $out/share/lys-calendar-client/icons/hicolor/scalable/actions $(cat calendar/resources/icons.txt)
      '';

      postFixup = ''
        wrapProgram $out/bin/lys-calendar-client --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
      '';

      doInstallCheck = true;
      nativeInstallCheckInputs = [pkgs.desktop-file-utils];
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
        $out/bin/lys-calendar-client --version | grep -qxF "lys-calendar-client $version"
        status=0
        $out/bin/lys-calendar-client --bogus > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-calendar-client --bogus exited $status, want 2" >&2
          exit 1
        fi
        desktop-file-validate $out/share/applications/dev.stubbe.lys.calendar.desktop
        for icon in $(cat calendar/resources/icons.txt); do
          test -f $out/share/lys-calendar-client/icons/hicolor/scalable/actions/$icon.svg
        done
        runHook postInstallCheck
      '';

      passthru = {inherit libs;};

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the calendars, todos and reminders of the lys desktop, and their window";
        homepage = "https://github.com/stubbedev/lys/tree/main/calendar";
        mainProgram = "lys-calendar-client";
        platforms = lib.platforms.linux;
      };
    };
  };
}
