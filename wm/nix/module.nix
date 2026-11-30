{self, ...}: let
  sessionTarget = "lys-wm-session.target";

  upgrade = {
    lib,
    pkgs,
    cfg,
  }: {
    description = "Move the running lys-wm session to the lys-wm installed with it";
    exec = "${lib.getExe' cfg.package "lys-wmctl"} upgrade --notice ${lib.getExe cfg.package}";
    clients = lib.optional (cfg.clients != {}) "${pkgs.writeShellScript "lys-wm-restart-clients" ''
      set -euo pipefail
      for unit in "$@"; do
        pid=$(${pkgs.systemd}/bin/systemctl --user show -P MainPID "$unit")
        [[ $pid != 0 ]] || continue
        exe=$(${pkgs.coreutils}/bin/readlink "/proc/$pid/exe") || continue
        [[ $(${pkgs.systemd}/bin/systemctl --user show -P ExecStart "$unit") =~ (/nix/store/[^/\ \;]+) ]]
        [[ $exe == "''${BASH_REMATCH[1]}"/* ]] || ${pkgs.systemd}/bin/systemctl --user restart "$unit"
      done
    ''} ${lib.escapeShellArgs (lib.attrNames cfg.clients)}";
    triggers = lib.attrValues cfg.clients;
  };

  options = {
    lib,
    pkgs,
    description,
  }: {
    enable = lib.mkEnableOption description;
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-wm;
      defaultText = lib.literalExpression "lys-wm.packages.\${pkgs.stdenv.hostPlatform.system}.lys-wm";
      description = "The lys-wm package to run.";
    };
    clients = lib.mkOption {
      type = lib.types.attrsOf lib.types.package;
      default = {};
      example = lib.literalExpression ''{ "lys-shell.service" = config.programs.lys-shell.package; }'';
      description = ''
        User units of the session's clients, each with the package it runs. A
        switch restarts them only once lys-wm-upgrade.service has moved the
        session to the new lys-wm, and only those whose process does not run
        the package their unit names; while an upgrade fails they stay on the
        build that matches the running compositor.
      '';
    };
  };
in {
  flake.nixosModules.lys-wm = {
    config,
    lib,
    pkgs,
    modulesPath,
    ...
  }: let
    cfg = config.programs.lys-wm;
  in {
    options.programs.lys-wm = options {
      inherit lib pkgs;
      description = "lys-wm, a tiling Wayland compositor, as a display manager session";
    };

    config = lib.mkIf cfg.enable (lib.mkMerge [
      {
        environment.systemPackages = [cfg.package];
        programs.foot.enable = lib.mkDefault true;
        systemd.packages = [cfg.package];
        security.pam.loginLimits = [
          {
            domain = "*";
            type = "-";
            item = "rtprio";
            value = "1";
          }
          {
            domain = "*";
            type = "-";
            item = "nice";
            value = "-10";
          }
        ];
        services.displayManager.sessionPackages = [cfg.package];
        xdg.portal.configPackages = lib.mkDefault [cfg.package];
        systemd.user.services.lys-wm-upgrade = let
          unit = upgrade {inherit lib pkgs cfg;};
        in {
          inherit (unit) description;
          wantedBy = [sessionTarget];
          partOf = [sessionTarget];
          restartTriggers = unit.triggers;
          serviceConfig =
            {
              Type = "oneshot";
              RemainAfterExit = true;
              ExecStart = unit.exec;
            }
            // lib.optionalAttrs (unit.clients != []) {ExecStartPost = unit.clients;};
        };
      }
      (import (modulesPath + "/programs/wayland/wayland-session.nix") {
        inherit lib pkgs;
        enableXWayland = false;
        enableWlrPortal = false;
        enableGtkPortal = false;
      })
    ]);
  };

  flake.homeModules.lys-wm = {
    config,
    lib,
    pkgs,
    ...
  }: let
    cfg = config.programs.lys-wm;
  in {
    options.programs.lys-wm = options {
      inherit lib pkgs;
      description = "lys-wm, a tiling Wayland compositor, and its systemd user session target";
    };

    config = lib.mkIf cfg.enable {
      home.packages = [cfg.package];
      programs.foot.enable = lib.mkDefault true;
      xdg.configFile."systemd/user/${sessionTarget}".source = "${cfg.package}/share/systemd/user/${sessionTarget}";
      systemd.user.services.lys-wm-upgrade = let
        unit = upgrade {inherit lib pkgs cfg;};
      in {
        Unit = {
          Description = unit.description;
          PartOf = [sessionTarget];
          X-Restart-Triggers = map toString unit.triggers;
        };
        Service =
          {
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart = unit.exec;
          }
          // lib.optionalAttrs (unit.clients != []) {ExecStartPost = unit.clients;};
        Install.WantedBy = [sessionTarget];
      };
    };
  };
}
