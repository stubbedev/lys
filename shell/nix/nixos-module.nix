self:
{
  config,
  options,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.programs.lys-shell;
  followsLysWm = options.programs ? lys-wm && config.programs.lys-wm.enable;
  units =
    lib.optionalAttrs cfg.systemd.enable { "lys-shell.service" = cfg.package; }
    // lib.optionalAttrs cfg.portal.enable { "xdg-desktop-portal-lys-shell.service" = cfg.package; };
in
{
  imports = [
    (lib.mkRemovedOptionModule [ "programs" "lys-shell" "secrets" "enable" ] ''
      lys-secrets moved to its own flake, github:stubbedev/lys-secrets: import
      its nixosModules.lys-secrets or .lys-login and set `services.lys-secrets.enable = true;`.
    '')
    (lib.mkRemovedOptionModule [ "programs" "lys-shell" "greeter" ] ''
      lys-login moved to its own flake, github:stubbedev/lys-login: import
      its nixosModules.lys-secrets or .lys-login and use `programs.lys-login.greeter`.
    '')
    (lib.mkRemovedOptionModule [ "programs" "lys-shell" "lock" ] ''
      lys-login moved to its own flake, github:stubbedev/lys-login: import
      its nixosModules.lys-secrets or .lys-login and use `programs.lys-login.lock`.
    '')
  ];

  options.programs.lys-shell = {
    enable = lib.mkEnableOption "the lys-shell desktop shell";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-shell;
      defaultText = lib.literalExpression "lys-shell.packages.\${system}.lys-shell";
      description = "The lys-shell package to install.";
    };

    autoInstallDependencies = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = ''
        Enable the backing system services lys-shell integrates with: BlueZ
        (bluetooth). Set with `mkDefault` so your own settings win.
        Networking (NetworkManager), lys-power (the power profile), and
        PipeWire are intentionally left out — enable
        those deliberately to avoid clashing with your setup.
      '';
    };

    settingsApp = {
      enable = lib.mkOption {
        type = lib.types.bool;
        default = true;
        description = ''
          Install lys-settings, the settings app the launcher, the dashboard and
          `lys-shell panel settings` open. It is a package of its own; without it
          those find nothing to open, and the launcher offers no settings pages.
        '';
      };

      package = lib.mkOption {
        type = lib.types.package;
        default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-settings;
        defaultText = lib.literalExpression "lys.packages.\${system}.lys-settings";
        description = "The lys-settings package to install.";
      };
    };

    systemd = {
      enable = lib.mkEnableOption ''
        a systemd user service that runs `lys-shell shell` in the graphical session.
        Leave this off if you start the bar from your compositor config instead'';

      target = lib.mkOption {
        type = lib.types.str;
        default = "graphical-session.target";
        description = "Systemd target the lys-shell user service binds to.";
      };
    };

    portal = {
      enable = lib.mkOption {
        type = lib.types.bool;
        default = true;
        description = ''
          Register lys-shell as the xdg-desktop-portal backend so screen sharing,
          screenshots, remote control, global shortcuts, appearance settings,
          notifications, wallpaper, idle-inhibit, file/app/print dialogs and the
          rest work on any Wayland compositor. lys-shell implements every interface
          natively, so this enables `xdg.portal`, adds only lys-shell to
          `extraPortals`, routes everything to it via `xdg.portal.config.common`
          (with `mkDefault`, so your own routing wins), and defines the
          `xdg-desktop-portal-lys-shell` user service the frontend activates. No
          xdg-desktop-portal-gtk needed. It also turns on
          `xdg.portal.xdgOpenUsePortal` (with `mkDefault`): xdg-utils' `xdg-open`
          knows no lys desktop, so without it it guesses an app from
          `[Default Applications]` alone and never asks; through the portal it
          opens with the default the mime-apps lists name, and lys-shell's app
          chooser asks when there is none.
        '';
      };
    };

  };

  config = lib.mkIf cfg.enable (
    lib.mkMerge [
      {
        environment.systemPackages = [
          cfg.package
        ]
        ++ lib.optional cfg.settingsApp.enable cfg.settingsApp.package;
        services.userdbd.enable = true;

        systemd.user.services.lys-shell = lib.mkIf cfg.systemd.enable {
          description = "lys-shell desktop shell";
          partOf = [ cfg.systemd.target ];
          # The recorder captures via the xdg-desktop-portal ScreenCast interface
          # over PipeWire; order after (and weakly want) both so they're up when
          # the shell starts. Wants is weak: a missing unit just logs.
          after = [
            cfg.systemd.target
            "pipewire.service"
            "xdg-desktop-portal.service"
          ];
          wants = [
            "pipewire.service"
            "xdg-desktop-portal.service"
          ];
          wantedBy = [ cfg.systemd.target ];
          # D-Bus activation (a Notify before the shell is up) must not start
          # the shell outside the session: with no compositor it exits, and
          # Restart= would loop it. Requisite fails that start at once.
          requisite = [ cfg.systemd.target ];
          # NixOS gives a unit a PATH of its own; the shell starts programs
          # from the system profile, `lys-login lock` among them.
          path = [ "/run/current-system/sw" ];
          restartIfChanged = !followsLysWm;
          serviceConfig = {
            ExecStart = "${lib.getExe cfg.package} shell";
            Restart = "on-failure";
            RestartSec = 3;
            Slice = "session.slice";
          };
        };

        # A notification sent before the shell is up starts the user service
        # and waits for it.
        services.dbus.packages = lib.mkIf cfg.systemd.enable [
          (pkgs.linkFarm "lys-shell-notifications-activation" {
            "share/dbus-1/services/org.freedesktop.Notifications.service" =
              import ./notifications-activation.nix cfg.package;
          })
        ];
      }

      (lib.mkIf cfg.portal.enable {
        xdg.portal = {
          enable = true;
          # lys-shell implements every interface natively — no xdg-desktop-portal-gtk.
          extraPortals = [ cfg.package ];
          # Route everything to lys-shell regardless of XDG_CURRENT_DESKTOP. mkDefault
          # so a user's own xdg.portal.config wins.
          config.common = lib.mkDefault {
            default = [ "lys-shell" ];
          };
          xdgOpenUsePortal = lib.mkDefault true;
        };

        # The frontend D-Bus-activates this via the .portal's DBusName /
        # SystemdService; it is not wantedBy the session (started on demand).
        #
        # MUST NOT be After/Requires xdg-desktop-portal.service: the frontend
        # activates this backend (StartServiceByName) while it is still itself
        # activating, so ordering the backend after the frontend deadlocks both
        # — the frontend blocks on the backend's interfaces, the backend blocks
        # on the frontend finishing — until 25s D-Bus timeouts break it and the
        # frontend fails. graphical-session.target ordering is enough.
        systemd.user.services.xdg-desktop-portal-lys-shell = {
          description = "lys-shell xdg-desktop-portal backend";
          restartIfChanged = !followsLysWm;
          partOf = [ "graphical-session.target" ];
          after = [ "graphical-session.target" ];
          serviceConfig = {
            Type = "dbus";
            BusName = "org.freedesktop.impl.portal.desktop.lys";
            ExecStart = "${lib.getExe cfg.package} portal";
            Restart = "on-failure";
            RestartSec = 3;
            Slice = "session.slice";
          };
        };
      })

      (lib.optionalAttrs (options.programs ? lys-wm) {
        programs.lys-wm.clients = lib.mkIf config.programs.lys-wm.enable units;
      })

      (lib.mkIf cfg.autoInstallDependencies {
        hardware.bluetooth.enable = lib.mkDefault true;
      })
    ]
  );
}
