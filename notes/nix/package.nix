{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: let
    libs = with pkgs; [libva vulkan-loader];
  in {
    packages.lys-notes = lysGo.build {
      pname = "lys-notes";

      subPackages = ["notes/cmd/lys-notes" "notes/cmd/lys-notes-client"];

      goPackages = ["desktop/cmd/install-icons"];

      resources = ["notes/resources"];

      ldflags = [
        "-s"
        "-w"
        "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${pkgs.xkeyboard-config}/share/X11/xkb"
      ];

      doCheck = false;

      nativeBuildInputs = [pkgs.makeWrapper];

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute notes/resources/lys-notes.service $out/lib/systemd/user/lys-notes.service \
          --replace-fail /usr/bin/lys-notes "$out/bin/lys-notes"
        substitute notes/resources/dev.stubbe.lys.Notes1.service $out/share/dbus-1/services/dev.stubbe.lys.Notes1.service \
          --replace-fail /usr/bin/lys-notes "$out/bin/lys-notes"
        substitute notes/resources/lys-notes-client.service $out/lib/systemd/user/lys-notes-client.service \
          --replace-fail /usr/bin/lys-notes-client "$out/bin/lys-notes-client"
        substitute notes/resources/dev.stubbe.lys.NotesClient1.service $out/share/dbus-1/services/dev.stubbe.lys.NotesClient1.service \
          --replace-fail /usr/bin/lys-notes-client "$out/bin/lys-notes-client"
        install -Dm0644 notes/resources/dev.stubbe.lys.notes.desktop -t $out/share/applications
        install -Dm0644 notes/resources/lys-notes-client.svg -t $out/share/icons/hicolor/scalable/apps
        go tool install-icons $out/share/lys-notes-client/icons/hicolor/scalable/actions $(cat notes/resources/icons.txt)
      '';

      postFixup = ''
        wrapProgram $out/bin/lys-notes-client --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
      '';

      doInstallCheck = true;
      nativeInstallCheckInputs = [pkgs.desktop-file-utils];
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
        $out/bin/lys-notes-client --version | grep -qxF "lys-notes-client $version"
        status=0
        $out/bin/lys-notes-client --bogus > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-notes-client --bogus exited $status, want 2" >&2
          exit 1
        fi
        desktop-file-validate $out/share/applications/dev.stubbe.lys.notes.desktop
        for icon in $(cat notes/resources/icons.txt); do
          test -f $out/share/lys-notes-client/icons/hicolor/scalable/actions/$icon.svg
        done
        runHook postInstallCheck
      '';

      passthru = {inherit libs;};

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the notes of the lys desktop, and their window";
        homepage = "https://github.com/stubbedev/lys/tree/main/calendar";
        mainProgram = "lys-notes-client";
        platforms = lib.platforms.linux;
      };
    };
  };
}
