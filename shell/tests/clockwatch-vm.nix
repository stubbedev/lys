{
  pkgs,
  lib,
  self,
}:

let
  pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-shell;
  probe = pkg.overrideAttrs (_: {
    pname = "lys-shell-clockwatch-test";
    goTests = [
      "shell/internal/clockwatch"
      "lib/timerfd"
    ];
    buildPhase = ''
      runHook preBuild
      go test -c -o clockwatch.test ./shell/internal/clockwatch
      go test -c -o timerfd.test ./lib/timerfd
      runHook postBuild
    '';
    installPhase = ''
      install -Dm0755 -t $out/bin clockwatch.test timerfd.test
    '';
    postInstall = "";
    postFixup = "";
    doCheck = false;
  });
in
{
  name = "internal/clockwatch sees a step of the clock and a suspend as jumps, and lib/timerfd counts a suspend";
  module = {
    virtualisation = {
      useNixStoreImage = true;
      mountHostNixStore = false;
      sharedDirectories = lib.mkForce { };
    };
  };
  script = ''
    machine.wait_for_unit("multi-user.target")
    flags = "-test.v -test.count=1"
    probe = f"${probe}/bin/clockwatch.test {flags}"
    machine.succeed(f"LYS_CLOCKWATCH_VM=1 {probe} -test.run 'TestAStepOfTheClockIsAJump' >&2", timeout=120)
    machine.succeed(f"LYS_CLOCKWATCH_VM=1 {probe} -test.run 'TestAResumeIsAJump' >&2", timeout=180)
    machine.succeed(f"LYS_TIMERFD_VM=1 ${probe}/bin/timerfd.test {flags} -test.run 'TestADeadlineThatPassesInASuspendRingsOnTheResume' >&2", timeout=180)
  '';
}
