{
  self,
  inputs,
  ...
}: {
  perSystem = {
    lib,
    pkgs,
    ...
  }: let
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-agents;
    units = "${pkg}/lib/systemd/user";
    homeWith = settings:
      (inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules = [
          self.homeModules.lys-agents
          {
            home = {
              username = "u";
              homeDirectory = "/home/u";
              stateVersion = "25.11";
            };
            services.lys-agents = {enable = true;} // settings;
          }
        ];
      }).config;
    home = homeWith {};
    refused = settings: !(builtins.tryEval (homeWith settings).home.packages).success;
    nixos =
      (inputs.nixpkgs.lib.nixosSystem {
        inherit (pkgs.stdenv.hostPlatform) system;
        modules = [
          self.nixosModules.lys-agents
          {
            services.lys-agents.enable = true;
            boot.loader.grub.enable = false;
            fileSystems."/" = {
              device = "none";
              fsType = "tmpfs";
            };
            system.stateVersion = "25.11";
          }
        ];
      }).config;
    fail = cond: message: lib.optionalString cond "echo ${lib.escapeShellArg message} >&2; exit 1";
  in {
    checks.package = pkgs.runCommand "lys-agents-package" {} ''
      grep -qxF 'ExecStart=${pkg}/bin/lys-agentd' ${units}/lys-agentd.service
      grep -qxF 'ListenStream=%t/lys-agents/service.sock' ${units}/lys-agentd.socket
      if grep -q '^WantedBy=' ${units}/lys-agentd.service; then echo 'lys-agentd.service is installed into a target; only its socket starts it' >&2; exit 1; fi
      grep -qxF 'Exec=${pkg}/bin/lys-agents --service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.AgentsClient1.service
      grep -qxF 'SystemdService=lys-agents.service' ${pkg}/share/dbus-1/services/dev.stubbe.lys.AgentsClient1.service
      grep -qxF 'ExecStart=${pkg}/bin/lys-agents --service' ${units}/lys-agents.service
      if grep -q '^WantedBy=' ${units}/lys-agents.service; then echo 'lys-agents.service is installed into a target; only D-Bus starts it' >&2; exit 1; fi
      grep -qxF 'Exec=lys-agents' ${pkg}/share/applications/dev.stubbe.lys.agents.desktop
      test -f ${pkg}/share/icons/hicolor/scalable/apps/lys-agents.svg
      touch $out
    '';

    checks.hm-module = pkgs.runCommand "lys-agents-hm-module" {} ''
      ${fail (home.xdg.configFile."systemd/user/lys-agentd.service".source != "${units}/lys-agentd.service") "the service is not the package's"}
      ${fail (home.xdg.configFile."systemd/user/sockets.target.wants/lys-agentd.socket".source != "${units}/lys-agentd.socket") "nothing listens on the socket"}
      ${fail (home.xdg.configFile."systemd/user/lys-agents.service".source != "${units}/lys-agents.service") "the window's unit is not the package's"}
      ${fail (home.xdg.dataFile."dbus-1/services/dev.stubbe.lys.AgentsClient1.service".source != "${pkg}/share/dbus-1/services/dev.stubbe.lys.AgentsClient1.service") "the window's activation file is not the package's"}
      ${fail (!lib.elem pkg home.home.packages) "lys-agent is not installed"}
      ${fail (!refused {hooks.Stop = [{command = ["a"];}];}) "hooks is taken although nothing reads it"}
      ${fail (!refused {mcpServers.a.command = "a";}) "mcpServers is taken although nothing reads it"}
      ${fail (!refused {languageServers.a.command = ["a"];}) "languageServers is taken although nothing reads it"}
      touch $out
    '';

    checks.nixos-module = pkgs.runCommand "lys-agents-nixos-module" {} ''
      ${fail (!lib.elem pkg nixos.services.dbus.packages) "lys-agents is not in services.dbus.packages"}
      ${fail (!lib.elem pkg nixos.systemd.packages) "lys-agents is not in systemd.packages"}
      ${fail (nixos.systemd.user.sockets.lys-agentd.wantedBy != ["sockets.target"]) "nothing listens on the socket"}
      ${fail (!lib.elem pkg nixos.environment.systemPackages) "lys-agent is not installed"}
      touch $out
    '';
  };
}
