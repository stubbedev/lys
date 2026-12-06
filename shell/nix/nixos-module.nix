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
  networkmanager = config.networking.networkmanager;
  vpnKeyfile = import ./vpn-keyfile.nix lib;
  oneLine = lib.types.strMatching vpnKeyfile.oneLine;
  secretFile = lib.types.addCheck lib.types.externalPath (path: !lib.hasInfix "\n" path);
  vpnProfileName = "[A-Za-z0-9_-]+";
  declaredVpnProfiles = pkgs.linkFarm "lys-shell-vpn-profiles" (
    lib.mapAttrsToList (name: profile: {
      name = vpnKeyfile.fileName name;
      path = pkgs.writeText (vpnKeyfile.fileName name) (vpnKeyfile.keyfile name profile);
    }) cfg.vpn.profiles
  );
  writeVpnProfiles = pkgs.writeShellApplication {
    name = "lys-shell-vpn-profiles";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.diffutils
      networkmanager.package
    ];
    runtimeEnv = {
      LYS_SHELL_VPN_FROM_FILE = vpnKeyfile.fromFile;
      LYS_SHELL_VPN_ONE_LINE = vpnKeyfile.oneLine;
    };
    text = builtins.readFile ./vpn-profiles.sh;
  };
  followsLysWm = options.programs ? lys-wm && config.programs.lys-wm.enable;
  sessionComponent = import ./session-component.nix lib;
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

    vpn.profiles = lib.mkOption {
      type = lib.types.attrsOf (
        lib.types.submodule (
          { name, ... }:
          {
            options = {
              name = lib.mkOption {
                type = oneLine;
                default = name;
                defaultText = lib.literalMD "the attribute name";
                description = "The name the network dropdown shows.";
              };
              protocol = lib.mkOption {
                type = lib.types.enum vpnKeyfile.protocols;
                description = "The openconnect protocol of the gateway, one lys-shell signs in to itself.";
              };
              gateway = lib.mkOption {
                type = lib.types.nullOr oneLine;
                default = null;
                example = "vpn.example.com";
                description = "The gateway's host name or address, without a scheme or a path. Set this or `gatewayFile`.";
              };
              gatewayFile = lib.mkOption {
                type = lib.types.nullOr secretFile;
                default = null;
                example = "/run/secrets/vpn-work-gateway";
                description = ''
                  A file holding the gateway alone, read as root whenever the
                  profile is written, so the gateway stays out of the Nix store.
                  One line; a trailing newline is dropped. Set this or `gateway`.
                '';
              };
              username = lib.mkOption {
                type = lib.types.nullOr oneLine;
                default = null;
                description = "The sign-in username. `null`, with no `usernameFile`, asks for it.";
              };
              usernameFile = lib.mkOption {
                type = lib.types.nullOr secretFile;
                default = null;
                example = "/run/secrets/vpn-work-username";
                description = ''
                  A file holding the sign-in username alone, read as root whenever
                  the profile is written, so the username stays out of the Nix
                  store. One line; a trailing newline is dropped. Not with `username`.
                '';
              };
              sso = lib.mkOption {
                type = lib.types.bool;
                default = false;
                description = "Sign in through the browser (SAML) instead of a username and a password.";
              };
            };
          }
        )
      );
      default = { };
      example = lib.literalExpression ''
        {
          work = {
            protocol = "gp";
            gateway = "vpn.example.com";
            username = "me";
          };
        }
      '';
      description = ''
        OpenConnect VPN profiles lys-shell signs in to as NetworkManager's
        secret agent, written as system NetworkManager keyfiles
        (`/etc/NetworkManager/system-connections/lys-shell-vpn-<name>.nmconnection`,
        root-owned, mode 0600). The attribute name fixes the profile's UUID,
        which keys lys-shell's sign-in cache, so it survives rebuilds and
        renames. A profile is written when it is missing or still exactly
        what lys-shell last wrote; one edited since, in the network dropdown
        or elsewhere, is kept as edited. Removing a declaration removes its
        profile unless it was edited. A `gatewayFile` or `usernameFile` that
        is missing or not one line fails the service with its path and writes
        nothing for that profile; the other profiles are still written. Needs
        NetworkManager, and adds its openconnect plugin.
      '';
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
          }
          // sessionComponent;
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
          }
          // sessionComponent;
        };
      })

      {
        assertions = [
          {
            assertion = cfg.vpn.profiles == { } || networkmanager.enable;
            message = "programs.lys-shell.vpn.profiles are NetworkManager profiles: set networking.networkmanager.enable.";
          }
        ]
        ++ lib.concatLists (
          lib.mapAttrsToList (name: profile: [
            {
              assertion = builtins.match vpnProfileName name != null;
              message = "programs.lys-shell.vpn.profiles.\"${name}\" names a file: use only letters, digits, - and _.";
            }
            {
              assertion = (profile.gateway == null) != (profile.gatewayFile == null);
              message = "programs.lys-shell.vpn.profiles.\"${name}\" needs exactly one of gateway and gatewayFile.";
            }
            {
              assertion = profile.username == null || profile.usernameFile == null;
              message = "programs.lys-shell.vpn.profiles.\"${name}\" sets both username and usernameFile: set one.";
            }
          ]) cfg.vpn.profiles
        );
      }

      (lib.mkIf (cfg.vpn.profiles != { }) {
        networking.networkmanager.plugins = [ pkgs.networkmanager-openconnect ];
      })

      (lib.mkIf networkmanager.enable {
        systemd.services.lys-shell-vpn-profiles = {
          description = "lys-shell's declared VPN profiles";
          wantedBy = [ "multi-user.target" ];
          requires = [ "NetworkManager.service" ];
          after = [ "NetworkManager.service" ];
          environment = {
            LYS_SHELL_VPN_PROFILES = declaredVpnProfiles;
            LYS_SHELL_VPN_CONNECTIONS = "/etc/NetworkManager/system-connections";
          };
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            StateDirectory = "lys-shell/vpn-profiles";
            StateDirectoryMode = "0700";
            UMask = "0077";
            ExecStart = lib.getExe writeVpnProfiles;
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
