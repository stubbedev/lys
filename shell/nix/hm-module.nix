self: {
  config,
  options,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.lys-shell;
  followsLysWm = options.programs ? lys-wm && config.programs.lys-wm.enable;
  userUnits = import ./user-units.nix lib {
    inherit (cfg) package;
    inherit (cfg.systemd) target;
  };
  userService = unit:
    lib.recursiveUpdate unit {
      Unit.X-RestartIfChanged = lib.mkIf followsLysWm false;
    };
  units =
    lib.optionalAttrs cfg.systemd.enable {"lys-shell.service" = cfg.package;}
    // lib.optionalAttrs cfg.portal.enable {"xdg-desktop-portal-lys-shell.service" = cfg.package;};
  busActivated =
    [
      "org.freedesktop.impl.portal.desktop.lys.service"
    ]
    ++ builtins.filter (name: lib.hasPrefix "dev.stubbe.lys." name && lib.hasSuffix ".service" name) (
      builtins.attrNames (builtins.readDir ../resources)
    );
  yamlFormat = pkgs.formats.yaml {};

  pkgIfPresent = name: lib.optional (builtins.hasAttr name pkgs) (builtins.getAttr name pkgs);

  # Modules referenced anywhere in the bar layout. Used to turn on what a
  # module needs only when that module is actually used.
  layoutZones = cfg.settings.bar.layout or [];
  layoutModules =
    lib.concatMap (
      zone: (zone.left or []) ++ (zone.center or []) ++ (zone.right or [])
    )
    layoutZones;
  usesMail = lib.elem "mail" layoutModules;

  # Settings the Bitwarden vault took to lys-secrets, with where they live
  # now; setting one here fails evaluation instead of being dropped.
  vaultMoved = {
    lock-after = "services.lys-secrets.vault.lockAfter (lys-secrets --vault-lock-after)";
    sync-interval = "services.lys-secrets.vault.syncInterval (lys-secrets --vault-sync-interval)";
  };
  bitwardenSettings = cfg.settings.modules.bitwarden or {};

  # Soft dependencies lys-shell integrates with, selected from the config. Theme
  # providers are spawned for wallpaper-driven color extraction.
  # Missing packages are skipped.
  themeProvider = cfg.settings.styling.theme-provider or "lys-shell";
  softDeps =
    lib.optionals (themeProvider == "matugen") (pkgIfPresent "matugen")
    ++ lib.optionals (themeProvider == "wallust") (pkgIfPresent "wallust")
    ++ lib.optionals (themeProvider == "pywal") (pkgIfPresent "pywal");
in {
  imports =
    [
      self.homeModules.lys-calendar
      self.homeModules.lys-contacts
      self.homeModules.lys-notes
      self.homeModules.lys-ctl
    ]
    ++ import ./removed-options.nix lib "homeModules" ": import it beside homeModules.lys-shell";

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
        Install the user-space soft dependencies lys-shell's config implies
        (theme-provider tools like matugen/wallust/pywal).
        System-level dependencies (NetworkManager, bluez,
        lys-power, pipewire/wireplumber) are not installed by home-manager — enable those
        at the NixOS level.
      '';
    };

    settings = lib.mkOption {
      type = yamlFormat.type;
      default = {};
      example = lib.literalExpression ''
        {
          bar.layout = [
            {
              monitor = "*";
              left = [ "dashboard" ];
              center = [ "clock" ];
              right = [ "battery" "network" "audio" "systray" ];
            }
          ];
          styling.appearance = "dark";
        }
      '';
      description = ''
        lys-shell configuration written to
        {file}`$XDG_CONFIG_HOME/lys-shell/config.yaml`. Leave empty to manage the
        file yourself.
      '';
    };

    settingsApp = {
      enable = lib.mkOption {
        type = lib.types.bool;
        default = true;
        description = ''
          Install lys-settings, the settings app the launcher and the
          dashboard open. It is a package of its own; without it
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
      enable = lib.mkOption {
        type = lib.types.bool;
        default = true;
        description = ''
          Run `lys-shell shell` from a systemd user service bound to the graphical
          session. Disable if you start the bar from your compositor config.
        '';
      };

      target = lib.mkOption {
        type = lib.types.str;
        default = config.wayland.systemd.target;
        defaultText = lib.literalExpression "config.wayland.systemd.target";
        description = "Systemd target the lys-shell user service binds to: the Wayland session's, lys-wm-session.target where lys-wm runs.";
      };
    };

    portal = {
      enable = lib.mkOption {
        type = lib.types.bool;
        default = false;
        description = ''
          Install lys-shell as the xdg-desktop-portal backend at the user level: the
          `.portal` interface declaration, the D-Bus activation file, a
          `xdg-desktop-portal-lys-shell` user service, and a generic `portals.conf`
          routing every interface to lys-shell (it implements them all natively — no
          xdg-desktop-portal-gtk).

          Off by default: on NixOS use the system module's
          `programs.lys-shell.portal.enable` instead (it routes via
          `xdg.portal.config` without writing a generic `portals.conf`). Enable
          this for non-NixOS / standalone home-manager setups.
        '';
      };
    };
  };

  config = lib.mkIf cfg.enable (
    {
      services.lys-calendar.enable = lib.mkDefault true;
      services.lys-contacts.enable = lib.mkDefault true;
      services.lys-notes.enable = lib.mkDefault true;
      programs =
        {
          lys-ctl.enable = lib.mkDefault true;
        }
        // lib.optionalAttrs (options.programs ? lys-wm) {
          lys-wm.clients = lib.mkIf config.programs.lys-wm.enable units;
        };
    }
    // lib.optionalAttrs (lib.hasAttrByPath ["services" "lys-mail"] options) {
      services.lys-mail.enable = lib.mkIf usesMail (lib.mkDefault true);
    }
    // {
      assertions =
        lib.mapAttrsToList (key: moved: {
          assertion = !(bitwardenSettings ? ${key});
          message = ''
            programs.lys-shell.settings.modules.bitwarden.${key} is gone: the
            Bitwarden vault moved to lys-secrets (github:stubbedev/lys-secrets).
            Set ${moved} instead.
          '';
        })
        vaultMoved;

      home.packages =
        [
          cfg.package
        ]
        ++ lib.optional cfg.settingsApp.enable cfg.settingsApp.package
        ++ lib.optionals cfg.autoInstallDependencies softDeps;

      xdg.configFile."lys-shell/config.yaml" = lib.mkIf (cfg.settings != {}) {
        source = yamlFormat.generate "lys-shell-config.yaml" cfg.settings;
      };

      systemd.user.services.lys-shell = lib.mkIf cfg.systemd.enable (userService userUnits.lys-shell);

      # User-level xdg-desktop-portal backend: discovery (.portal), D-Bus
      # activation, routing, and the activated service. The frontend reads these
      # from $XDG_DATA_HOME / $XDG_CONFIG_HOME.
      xdg.dataFile =
        lib.optionalAttrs cfg.portal.enable (
          lib.genAttrs
          (
            [
              "xdg-desktop-portal/portals/lys-shell.portal"
              "xdg-desktop-portal/portals/lys-shell-lys-wm.portal"
            ]
            ++ map (name: "dbus-1/services/${name}") busActivated
          )
          (path: {
            source = "${cfg.package}/share/${path}";
          })
        )
        # A notification sent before the shell is up starts the user service
        # and waits for it.
        // lib.optionalAttrs cfg.systemd.enable {
          "dbus-1/services/org.freedesktop.Notifications.service".source =
            import ./notifications-activation.nix cfg.package;
        };
      # Generic fallback config (read when no <desktop>-portals.conf matches).
      xdg.configFile."xdg-desktop-portal/portals.conf" = lib.mkIf cfg.portal.enable {
        source = "${cfg.package}/share/lys-shell/lys-shell-portals.conf";
      };

      systemd.user.services.xdg-desktop-portal-lys-shell = lib.mkIf cfg.portal.enable (
        userService userUnits.xdg-desktop-portal-lys-shell
      );
    }
  );
}
