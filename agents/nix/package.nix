{
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: let
    libs = with pkgs; [libva vulkan-loader];
  in {
    packages.lys-agents = lysGo.build {
      pname = "lys-agents";

      subPackages = ["agents/cmd/lys-agentd" "agents/cmd/lys-agent" "agents/cmd/lys-agents"];

      goPackages = ["desktop/cmd/install-icons"];

      resources = ["agents/resources"];

      ldflags = [
        "-s"
        "-w"
        "-X github.com/stubbedev/lys/lib/xkb.defaultRoot=${pkgs.xkeyboard-config}/share/X11/xkb"
      ];

      doCheck = false;

      nativeBuildInputs = [pkgs.makeWrapper];

      postInstall = ''
        install -Dm644 -t $out/lib/systemd/user agents/resources/lys-agentd.service agents/resources/lys-agentd.socket
        substituteInPlace $out/lib/systemd/user/lys-agentd.service --replace-fail /usr/bin/lys-agentd $out/bin/lys-agentd
        install -d $out/share/dbus-1/services
        substitute agents/resources/lys-agents.service $out/lib/systemd/user/lys-agents.service \
          --replace-fail /usr/bin/lys-agents "$out/bin/lys-agents"
        substitute agents/resources/dev.stubbe.lys.AgentsClient1.service $out/share/dbus-1/services/dev.stubbe.lys.AgentsClient1.service \
          --replace-fail /usr/bin/lys-agents "$out/bin/lys-agents"
        install -Dm0644 agents/resources/dev.stubbe.lys.agents.desktop -t $out/share/applications
        install -Dm0644 agents/resources/lys-agents.svg -t $out/share/icons/hicolor/scalable/apps
        go tool install-icons $out/share/lys-agents/icons/hicolor/scalable/actions $(cat agents/resources/icons.txt)
      '';

      postFixup = ''
        wrapProgram $out/bin/lys-agents --prefix LD_LIBRARY_PATH : "${lib.makeLibraryPath libs}"
      '';

      doInstallCheck = true;
      nativeInstallCheckInputs = [pkgs.desktop-file-utils];
      installCheckPhase = ''
        runHook preInstallCheck
        $out/bin/lys-agentd --version | grep -qxF "lys-agentd $version"
        $out/bin/lys-agent --version | grep -qxF "lys-agent $version"
        export HOME=$TMPDIR
        $out/bin/lys-agents --version | grep -qxF "lys-agents $version"
        status=0
        $out/bin/lys-agents --bogus > /dev/null 2>&1 || status=$?
        if [ "$status" -ne 2 ]; then
          echo "lys-agents --bogus exited $status, want 2" >&2
          exit 1
        fi
        desktop-file-validate $out/share/applications/dev.stubbe.lys.agents.desktop
        for icon in $(cat agents/resources/icons.txt); do
          test -f $out/share/lys-agents/icons/hicolor/scalable/actions/$icon.svg
        done
        runHook postInstallCheck
      '';

      passthru = {inherit libs;};

      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the coding agents of the lys desktop, and their window";
        homepage = "https://github.com/stubbedev/lys/tree/main/agents";
        mainProgram = "lys-agents";
        platforms = lib.platforms.linux;
      };
    };
  };
}
