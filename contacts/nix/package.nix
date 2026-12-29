{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-contacts = lysGo.build {
      pname = "lys-contacts";

      subPackages = ["contacts/cmd/lys-contacts"];

      resources = ["contacts/resources"];

      ldflags = ["-s" "-w"];

      doCheck = false;

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute contacts/resources/lys-contacts.service $out/lib/systemd/user/lys-contacts.service \
          --replace-fail /usr/bin/lys-contacts "$out/bin/lys-contacts"
        substitute contacts/resources/dev.stubbe.lys.Contacts1.service $out/share/dbus-1/services/dev.stubbe.lys.Contacts1.service \
          --replace-fail /usr/bin/lys-contacts "$out/bin/lys-contacts"
      '';

      doInstallCheck = true;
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
        runHook postInstallCheck
      '';

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the contacts of the lys desktop";
        homepage = "https://github.com/stubbedev/lys/tree/main/contacts";
        mainProgram = "lys-contacts";
        platforms = lib.platforms.linux;
      };
    };
  };
}
