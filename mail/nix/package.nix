{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-mail = lysGo.build {
      pname = "lys-mail";

      subPackages = ["mail/cmd/lys-mail" "mail/cmd/lys-mail-body"];

      resources = ["mail/resources"];

      ldflags = ["-s" "-w"];

      doCheck = false;

      postInstall = ''
        install -d $out/lib/systemd/user $out/share/dbus-1/services
        substitute mail/resources/lys-mail.service $out/lib/systemd/user/lys-mail.service \
          --replace-fail /usr/bin/lys-mail "$out/bin/lys-mail"
        substitute mail/resources/dev.stubbe.lys.Mail1.service $out/share/dbus-1/services/dev.stubbe.lys.Mail1.service \
          --replace-fail /usr/bin/lys-mail "$out/bin/lys-mail"
      '';

      doInstallCheck = true;
      installCheckPhase = ''
        runHook preInstallCheck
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
        runHook postInstallCheck
      '';

      meta = {
        description = "the lys desktop's mail accounts, sync and store";
        homepage = "https://github.com/stubbedev/lys/tree/main/mail";
        license = import ../../packaging/licenses.nix lib ../packaging/licenses.spdx;
        mainProgram = "lys-mail";
        platforms = lib.platforms.linux;
      };
    };
  };
}
