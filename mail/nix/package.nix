{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    self',
    ...
  }: let
    libs = with pkgs; [libva vulkan-loader];
  in {
    packages.lys-mail = lysGo.build {
      pname = "lys-mail";

      subPackages = ["mail/cmd/lys-mail" "mail/cmd/lys-mail-body" "mail/cmd/lys-mail-client"];

      goPackages = ["desktop/cmd/install-icons"];

      resources = ["mail/resources"];

      ldflags = [
        "-s"
        "-w"
        "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${pkgs.xkeyboard-config}/share/X11/xkb"
      ];

      doCheck = false;

      nativeBuildInputs = [pkgs.makeWrapper];

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute mail/resources/lys-mail.service $out/lib/systemd/user/lys-mail.service \
          --replace-fail /usr/bin/lys-mail "$out/bin/lys-mail"
        substitute mail/resources/dev.stubbe.lys.Mail1.service $out/share/dbus-1/services/dev.stubbe.lys.Mail1.service \
          --replace-fail /usr/bin/lys-mail "$out/bin/lys-mail"
        substitute mail/resources/lys-mail-client.service $out/lib/systemd/user/lys-mail-client.service \
          --replace-fail /usr/bin/lys-mail-client "$out/bin/lys-mail-client"
        substitute mail/resources/dev.stubbe.lys.MailClient1.service $out/share/dbus-1/services/dev.stubbe.lys.MailClient1.service \
          --replace-fail /usr/bin/lys-mail-client "$out/bin/lys-mail-client"
        ln -s ${lib.getExe self'.packages.lys-docthumb} $out/bin/lys-docthumb
        install -Dm0644 mail/resources/dev.stubbe.lys.mail.desktop -t $out/share/applications
        install -Dm0644 mail/resources/lys-mail-client.svg -t $out/share/icons/hicolor/scalable/apps
        go tool install-icons $out/share/lys-mail-client/icons/hicolor/scalable/actions $(cat mail/resources/icons.txt)
      '';

      postFixup = ''
        wrapProgram $out/bin/lys-mail-client --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
      '';

      doInstallCheck = true;
      nativeInstallCheckInputs = [pkgs.desktop-file-utils];
      installCheckPhase = ''
        runHook preInstallCheck
        export HOME=$TMPDIR
        status=0
        $out/bin/lys-mail unexpected > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-mail with an argument exited $status, want 2" >&2
          exit 1
        fi
        status=0
        $out/bin/lys-mail-body > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 1 ]; then
          echo "lys-mail-body without a memory limit exited $status, want 1" >&2
          exit 1
        fi
        $out/bin/lys-mail-client --version | grep -qxF "lys-mail-client $version"
        status=0
        $out/bin/lys-mail-client --bogus > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-mail-client --bogus exited $status, want 2" >&2
          exit 1
        fi
        desktop-file-validate $out/share/applications/dev.stubbe.lys.mail.desktop
        grep -qxF "Exec=$out/bin/lys-mail-client --service" $out/share/dbus-1/services/dev.stubbe.lys.MailClient1.service
        for icon in $(cat mail/resources/icons.txt); do
          test -f $out/share/lys-mail-client/icons/hicolor/scalable/actions/$icon.svg
        done
        runHook postInstallCheck
      '';

      passthru = {inherit libs;};

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the lys desktop's mail service and mail client";
        homepage = "https://github.com/stubbedev/lys/tree/main/mail";
        mainProgram = "lys-mail-client";
        platforms = lib.platforms.linux;
      };
    };
  };
}
