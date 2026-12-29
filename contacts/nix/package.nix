{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: let
    libs = with pkgs; [libva vulkan-loader];
  in {
    packages.lys-contacts = lysGo.build {
      pname = "lys-contacts";

      subPackages = ["contacts/cmd/lys-contacts" "contacts/cmd/lys-contacts-client"];

      goPackages = ["desktop/cmd/install-icons"];

      resources = ["contacts/resources"];

      ldflags = [
        "-s"
        "-w"
        "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${pkgs.xkeyboard-config}/share/X11/xkb"
      ];

      doCheck = false;

      nativeBuildInputs = [pkgs.makeWrapper];

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute contacts/resources/lys-contacts.service $out/lib/systemd/user/lys-contacts.service \
          --replace-fail /usr/bin/lys-contacts "$out/bin/lys-contacts"
        substitute contacts/resources/dev.stubbe.lys.Contacts1.service $out/share/dbus-1/services/dev.stubbe.lys.Contacts1.service \
          --replace-fail /usr/bin/lys-contacts "$out/bin/lys-contacts"
        substitute contacts/resources/lys-contacts-client.service $out/lib/systemd/user/lys-contacts-client.service \
          --replace-fail /usr/bin/lys-contacts-client "$out/bin/lys-contacts-client"
        substitute contacts/resources/dev.stubbe.lys.ContactsClient1.service $out/share/dbus-1/services/dev.stubbe.lys.ContactsClient1.service \
          --replace-fail /usr/bin/lys-contacts-client "$out/bin/lys-contacts-client"
        install -Dm0644 contacts/resources/dev.stubbe.lys.contacts.desktop -t $out/share/applications
        install -Dm0644 contacts/resources/lys-contacts-client.svg -t $out/share/icons/hicolor/scalable/apps
        go tool install-icons $out/share/lys-contacts-client/icons/hicolor/scalable/actions $(cat contacts/resources/icons.txt)
      '';

      postFixup = ''
        wrapProgram $out/bin/lys-contacts-client --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
      '';

      doInstallCheck = true;
      nativeInstallCheckInputs = [pkgs.desktop-file-utils];
      installCheckPhase = ''
        runHook preInstallCheck
        export HOME=$TMPDIR
        $out/bin/lys-contacts --version | grep -qxF "lys-contacts $version"
        status=0
        $out/bin/lys-contacts unexpected > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-contacts with an argument exited $status, want 2" >&2
          exit 1
        fi
        $out/bin/lys-contacts-client --version | grep -qxF "lys-contacts-client $version"
        status=0
        $out/bin/lys-contacts-client --bogus > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-contacts-client --bogus exited $status, want 2" >&2
          exit 1
        fi
        desktop-file-validate $out/share/applications/dev.stubbe.lys.contacts.desktop
        for icon in $(cat contacts/resources/icons.txt); do
          test -f $out/share/lys-contacts-client/icons/hicolor/scalable/actions/$icon.svg
        done
        runHook postInstallCheck
      '';

      passthru = {inherit libs;};

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the contacts of the lys desktop, and their window";
        homepage = "https://github.com/stubbedev/lys/tree/main/contacts";
        mainProgram = "lys-contacts-client";
        platforms = lib.platforms.linux;
      };
    };
  };
}
