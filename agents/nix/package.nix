{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-agents = lysGo.build {
      pname = "lys-agents";

      subPackages = ["agents/cmd/lys-agentd" "agents/cmd/lys-agent"];

      resources = ["agents/resources"];

      ldflags = ["-s" "-w"];

      doCheck = false;

      postInstall = ''
        install -Dm644 -t $out/lib/systemd/user agents/resources/lys-agentd.service agents/resources/lys-agentd.socket
        substituteInPlace $out/lib/systemd/user/lys-agentd.service --replace-fail /usr/bin/lys-agentd $out/bin/lys-agentd
      '';

      doInstallCheck = true;
      installCheckPhase = ''
        runHook preInstallCheck
        $out/bin/lys-agentd --version | grep -qxF "lys-agentd $version"
        $out/bin/lys-agent --version | grep -qxF "lys-agent $version"
        runHook postInstallCheck
      '';

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the coding agents of the lys desktop";
        homepage = "https://github.com/stubbedev/lys/tree/main/agents";
        mainProgram = "lys-agent";
        platforms = lib.platforms.linux;
      };
    };
  };
}
