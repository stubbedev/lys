{self, ...}: let
  sessionTarget = "lys-wm-session.target";
  noX11Bell = {
    name = "90-lys-no-x11-bell";
    config."context.properties"."module.x11.bell" = false;
  };

  otherVersion = 5;

  upgrade = {
    lib,
    pkgs,
    cfg,
    lysctl,
  }: {
    description = "Move the running lys-wm session to the lys-wm installed with it";
    exec = "${lysctl} compositor upgrade --notice ${lib.getExe cfg.package}";
    refused = 4;
    clients = lib.optional (cfg.clients != {}) "${pkgs.writeShellScript "lys-wm-restart-clients" ''
      set -euo pipefail
      code=0
      running=$(${lysctl} compositor binary) || code=$?
      case $code in
        0) ;;
        ${toString otherVersion}) exit 0 ;;
        *) exit "$code" ;;
      esac
      [[ $running -ef ${lib.escapeShellArg (lib.getExe cfg.package)} ]] || exit 0
      for unit in "$@"; do
        pid=$(${pkgs.systemd}/bin/systemctl --user show -P MainPID "$unit")
        [[ $pid != 0 ]] || continue
        exe=$(${pkgs.coreutils}/bin/readlink "/proc/$pid/exe") || continue
        [[ $(${pkgs.systemd}/bin/systemctl --user show -P ExecStart "$unit") =~ (/nix/store/[^/\ \;]+) ]]
        [[ $exe == "''${BASH_REMATCH[1]}"/* ]] || ${pkgs.systemd}/bin/systemctl --user --no-block restart "$unit"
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
        the package their unit names; while an upgrade is refused or fails
        they stay on the build that matches the running compositor.
      '';
    };
  };
  nixosModule = {
    config,
    lib,
    pkgs,
    modulesPath,
    ...
  }: let
    cfg = config.programs.lys-wm;
    lysctl = lib.getExe config.programs.lys-ctl.package;
  in {
    imports = [self.nixosModules.lys-ctl];

    options.programs.lys-wm =
      options {
        inherit lib pkgs;
        description = "lys-wm, a tiling Wayland compositor, as a display manager session";
      }
      // {
        terminalPackage = lib.mkPackageOption pkgs "ghostty" {
          nullable = true;
          extraDescription = "The terminal installed with the session, null for none. The built-in config's SUPER + Return runs ghostty.";
        };
      };

    config = lib.mkIf cfg.enable (lib.mkMerge [
      {
        environment.systemPackages = [cfg.package] ++ lib.optional (cfg.terminalPackage != null) cfg.terminalPackage;
        programs.lys-ctl.enable = lib.mkDefault true;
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
        services.pipewire.extraConfig.pipewire.${noX11Bell.name} = lib.mkDefault noX11Bell.config;
        xdg.portal.configPackages = lib.mkDefault [cfg.package];
        systemd.user.services.lys-wm-upgrade = let
          unit = upgrade {inherit lib pkgs cfg lysctl;};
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
              SuccessExitStatus = unit.refused;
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

  homeModule = {
    config,
    lib,
    pkgs,
    ...
  }: let
    cfg = config.programs.lys-wm;
    lysctl = lib.getExe config.programs.lys-ctl.package;
    yaml = pkgs.formats.yaml {};
    configFile = pkgs.runCommand "lys-wm-config.yaml" {} ''
      mkdir lys-wm
      cp ${yaml.generate "lys-wm-config.yaml" cfg.settings} lys-wm/config.yaml
      ${lib.getExe cfg.package} --check-config --config lys-wm/config.yaml
      cp lys-wm/config.yaml "$out"
    '';
    reload = pkgs.writeShellScript "lys-wm-reload" ''
      set -euo pipefail
      say() {
        [[ -z $2 ]] || while IFS= read -r line; do
          printf '%s: %s\n' "$1" "$line" >&2
        done <<< "$2"
      }
      status=0
      for socket in "$1"/*.sock; do
        [[ -S $socket ]] || continue
        code=0
        running=$(LYS_WM_SOCKET=$socket ${lysctl} compositor binary 2>&1) || code=$?
        case $code in
          0) ;;
          3) continue ;;
          ${toString otherVersion}) running= ;;
          *)
            say "$socket" "$running"
            status=1
            continue
            ;;
        esac
        if [[ -z $running || ! $running -ef ${lib.escapeShellArg (lib.getExe cfg.package)} ]]; then
          say "$socket" 'runs another lys-wm than this config was checked against; it takes the config when it upgrades or at the next login'
          continue
        fi
        code=0
        output=$(LYS_WM_SOCKET=$socket ${lysctl} compositor reload 2>&1) || code=$?
        case $code in
          0) ;;
          3) continue ;;
          *) status=1 ;;
        esac
        say "$socket" "$output"
      done
      exit "$status"
    '';
  in {
    imports = [self.homeModules.lys-ctl];

    options.programs.lys-wm =
      options {
        inherit lib pkgs;
        description = "lys-wm, a tiling Wayland compositor, and its systemd user session target";
      }
      // {
        settings = lib.mkOption {
          inherit (yaml) type;
          default = {};
          example = lib.literalExpression ''
            {
              gaps.inner = 6;
              binds = [
                { chord = "SUPER + Return"; action = "exec ghostty"; }
              ];
            }
          '';
          description = ''
            lys-wm configuration written to
            {file}`$XDG_CONFIG_HOME/lys-wm/config.yaml`, checked with
            `lys-wm --check-config` when it is built, so a key or value lys-wm
            would refuse fails the build with lys-wm's own error. A switch that
            changes it reloads every running session and prints what each
            reload did not apply. Leave empty to manage the file yourself.
          '';
        };
      };

    config = lib.mkIf cfg.enable {
      home.packages = [cfg.package];
      programs.lys-ctl.enable = lib.mkDefault true;
      home.file.".profile".text = ''
        . "${config.home.sessionVariablesPackage}/etc/profile.d/hm-session-vars.sh"
      '';
      wayland.systemd.target = lib.mkDefault sessionTarget;
      xdg.configFile."lys-wm/config.yaml" = lib.mkIf (cfg.settings != {}) {
        source = configFile;
      };
      home.activation.lys-wm-reload = lib.mkIf (cfg.settings != {}) (lib.hm.dag.entryAfter ["reloadSystemd"] ''
        if [[ ! -v oldGenPath ]] || ! ${lib.getExe' pkgs.diffutils "cmp"} --quiet "$oldGenPath/home-files/"${lib.escapeShellArg config.xdg.configFile."lys-wm/config.yaml".target} ${configFile}; then
          run ${reload} "''${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/lys-wm"
        fi
      '');
      programs.ghostty.enable = lib.mkDefault true;
      services.pipewire.configs = lib.mkIf config.services.pipewire.enable {
        ${noX11Bell.name} = lib.mkDefault noX11Bell.config;
      };
      xdg.configFile."pipewire/pipewire.conf.d/${noX11Bell.name}.conf" = lib.mkIf (!config.services.pipewire.enable) {
        text = builtins.toJSON noX11Bell.config;
      };
      xdg.configFile."systemd/user/${sessionTarget}".source = "${cfg.package}/share/systemd/user/${sessionTarget}";
      systemd.user.services.lys-wm-upgrade = let
        unit = upgrade {inherit lib pkgs cfg lysctl;};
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
            SuccessExitStatus = unit.refused;
          }
          // lib.optionalAttrs (unit.clients != []) {ExecStartPost = unit.clients;};
        Install.WantedBy = [sessionTarget];
      };
    };
  };
in {
  flake.nixosModules = import ../../nix/keyed.nix "nixosModules" {lys-wm = nixosModule;};
  flake.homeModules = import ../../nix/keyed.nix "homeModules" {lys-wm = homeModule;};
}
