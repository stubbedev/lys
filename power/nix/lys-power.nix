{
  lib,
  lysGo,
}:
lysGo.build {
  pname = "lys-power";

  subPackages = ["power/cmd/lys-power" "power/cmd/lys-power-sleep-hook"];

  resources = ["power/dist/lys-power.service" "power/dist/lys-power-brightness.service" "power/dist/lys-power-attention.service" "power/dist/dev.stubbe.lys.Attention1.service" "power/dist/lys-power.tmpfiles" "power/dist/dev.stubbe.lys.Power1.conf" "power/dist/dev.stubbe.lys.power.policy"];

  ldflags = [
    "-s"
  ];

  doCheck = false;

  postInstall = ''
    install -d $out/lib/systemd/system $out/lib/systemd/user $out/lib/systemd/system-sleep $out/lib/tmpfiles.d
    mv $out/bin/lys-power-sleep-hook $out/lib/systemd/system-sleep/lys-power
    substitute power/dist/lys-power.service $out/lib/systemd/system/lys-power.service \
      --replace-fail /usr/bin/lys-power "$out/bin/lys-power"
    substitute power/dist/lys-power-brightness.service $out/lib/systemd/user/lys-power-brightness.service \
      --replace-fail /usr/bin/lys-power "$out/bin/lys-power"
    substitute power/dist/lys-power-attention.service $out/lib/systemd/user/lys-power-attention.service \
      --replace-fail /usr/bin/lys-power "$out/bin/lys-power"
    install -d $out/share/dbus-1/services
    substitute power/dist/dev.stubbe.lys.Attention1.service $out/share/dbus-1/services/dev.stubbe.lys.Attention1.service \
      --replace-fail /usr/bin/lys-power "$out/bin/lys-power"
    install -m644 power/dist/lys-power.tmpfiles $out/lib/tmpfiles.d/lys-power.conf
    install -Dm644 power/dist/dev.stubbe.lys.Power1.conf $out/share/dbus-1/system.d/dev.stubbe.lys.Power1.conf
    install -Dm644 power/dist/dev.stubbe.lys.power.policy $out/share/polkit-1/actions/dev.stubbe.lys.power.policy
  '';

  doInstallCheck = true;
  installCheckPhase = ''
    runHook preInstallCheck
    $out/bin/lys-power version | grep -qxF "lys-power $version"
    test ! -e $out/bin/lys-power-sleep-hook
    if $out/lib/systemd/system-sleep/lys-power pre 2>/dev/null; then exit 1; fi
    grep -qxF "ExecStart=$out/bin/lys-power run" $out/lib/systemd/system/lys-power.service
    grep -qxF "ExecStart=$out/bin/lys-power brightness" $out/lib/systemd/user/lys-power-brightness.service
    grep -qxF "ExecStart=$out/bin/lys-power attention" $out/lib/systemd/user/lys-power-attention.service
    grep -qxF "Exec=$out/bin/lys-power attention" $out/share/dbus-1/services/dev.stubbe.lys.Attention1.service
    grep -qxF "SystemdService=lys-power-attention.service" $out/share/dbus-1/services/dev.stubbe.lys.Attention1.service
    grep -qxF "d /run/battery-charge 0755 root root -" $out/lib/tmpfiles.d/lys-power.conf
    grep -qF '<allow own="dev.stubbe.lys.Power1"/>' $out/share/dbus-1/system.d/dev.stubbe.lys.Power1.conf
    grep -qF 'dev.stubbe.lys.power.pause-system-units' $out/share/polkit-1/actions/dev.stubbe.lys.power.policy
    grep -qF 'dev.stubbe.lys.power.charge' $out/share/polkit-1/actions/dev.stubbe.lys.power.policy
    grep -qF 'dev.stubbe.lys.power.profile' $out/share/polkit-1/actions/dev.stubbe.lys.power.policy
    runHook postInstallCheck
  '';

  licenses = {
    spdx = ../packaging/licenses.spdx;
    copyright = ../packaging/debian/copyright;
  };

  meta = {
    description = "The lys desktop's adaptive battery charging and power profile policy";
    homepage = "https://github.com/stubbedev/lys/tree/main/power";
    mainProgram = "lys-power";
    platforms = lib.platforms.linux;
  };
}
