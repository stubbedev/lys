self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.programs.lys-login;
  yamlFormat = pkgs.formats.yaml {};
  lockService = import ./lock-pam-service.nix lib;

  # Directory the greeter remembers the last-selected session in. Must be
  # writable by the greeter's user; the tmpfiles rules below create it.
  greeterStateDir = "/var/lib/lys-greeter";

  # The greeter's config, and the runtime file the login screen's changes go
  # to: what `lys-login apply-config` writes and root's oneshot moves them to.
  greeterConfigPath = "/etc/lys-shell/config.yaml";
  greeterRuntimePath = "/var/lib/lys-login/greeter/runtime.yaml";
  greeterState = user: {
    directory = greeterStateDir;
    inherit user;
    group = user;
    mode = "0700";
  };
  greeterStateRule = user: let
    state = greeterState user;
  in "d ${state.directory} ${state.mode} ${state.user} ${state.group} -";

  # The directory the greeter records the frame it hands to the session in,
  # which the session's compositor reads: the greeter writes, any user reads.
  handOverDir = "/run/lys-login/handover";
  handOverRule = user: "d ${handOverDir} 0755 ${user} ${user} -";

  packagedService =
    lib.filterAttrs (key: _: !(lib.hasPrefix "Exec" key) && key != "Environment")
    (lib.listToAttrs (map (line: let
        kv = builtins.match "([^=]+)=(.*)" line;
      in
        lib.nameValuePair (lib.elemAt kv 0) (lib.elemAt kv 1))
      (lib.foldl' (acc: line:
        if lib.hasPrefix "[" line
        then acc // {section = line;}
        else if acc.section == "[Service]" && lib.hasInfix "=" line
        then acc // {lines = acc.lines ++ [line];}
        else acc) {
        section = "";
        lines = [];
      } (lib.splitString "\n" (builtins.readFile ../resources/lys-login.service))).lines));

  greeterCompositor = import ./greeter-compositor.nix {inherit lib pkgs;} {
    package = cfg.greeter.compositorPackage;
    inherit (cfg.greeter) renderer;
  };
  greeterCompositorExe = lib.getExe' greeterCompositor "lys-wm";

  # lys-wm draws the greeter's cursor, from the kiosk config's environment,
  # which falls back to XCURSOR_* when the greeter's config names none.
  #
  # The greeter runs as the unprivileged `greeter` user (home /var/empty) and
  # cannot read a normal user's often-0700 home, so a cursor theme installed only
  # via home-manager is invisible to it — with no theme resolvable it shows the
  # large built-in fallback cursor. So we don't invent a lys-shell-specific cursor
  # knob: we inherit the system-wide cursor the user already configures
  # (`environment.sessionVariables`, falling back to `environment.variables`) and
  # point XCURSOR_PATH at the system icon dir, where a theme installed via
  # `environment.systemPackages` lands. Set your cursor there — install the theme
  # system-wide and export XCURSOR_THEME/XCURSOR_SIZE — and the greeter follows.
  # A `greeter.settings.login.greeter.cursor-theme`/`cursor-size` takes the
  # place of the system's here, and in the greeter wins over the last session's
  # cursor with `match-cursor = false`; the former `greeter.settings.greeter.*` keys are read too, as
  # the greeter itself still reads them.
  # sessionVariables wins over variables (that's the layer users set cursor in).
  sysVars = config.environment.variables // config.environment.sessionVariables;
  greeterSettings = (cfg.greeter.settings.greeter or {}) // (cfg.greeter.settings.login.greeter or {});
  cursorName =
    if (greeterSettings.cursor-theme or "") != ""
    then greeterSettings.cursor-theme
    else (sysVars.XCURSOR_THEME or "");
  cursorSize =
    if (greeterSettings.cursor-size or null) != null
    then toString greeterSettings.cursor-size
    else (sysVars.XCURSOR_SIZE or "24");
  cursorEnv =
    [
      "XCURSOR_SIZE=${toString cursorSize}"
      "XCURSOR_PATH=/run/current-system/sw/share/icons"
    ]
    ++ lib.optional (cursorName != "") "XCURSOR_THEME=${cursorName}";

  sessionDirFlags = flag: none: dirs:
    if dirs == []
    then [none]
    else
      lib.concatMap (d: [
        flag
        d
      ])
      dirs;
  sessionDirArgs =
    sessionDirFlags "--sessions" "--no-sessions" cfg.greeter.session.dirs
    ++ sessionDirFlags "--xsessions" "--no-xsessions" cfg.greeter.session.x11Dirs;

  # The greetd `default_session` command: `lys-login kiosk` writes the
  # daemon's lys-wm kiosk config into the greeter's runtime directory and
  # becomes lys-wm with the greeter as its one program. The graphicsWrapper
  # (e.g. nixGL) wraps the whole launch, so lys-wm and the greeter both find
  # the host's GPU driver.
  greeterCommand = let
    wrapperPrefix = lib.optionalString (
      cfg.greeter.graphicsWrapper != []
    ) (lib.concatStringsSep " " cfg.greeter.graphicsWrapper + " ");
  in
    wrapperPrefix
    + lib.escapeShellArgs (
      ["env"]
      ++ cursorEnv
      ++ [
        (lib.getExe' cfg.package "lys-login")
        "kiosk"
        "--compositor"
        greeterCompositorExe
        "--"
      ]
      ++ greetArgs
    );

  greetArgs =
    [
      "--config"
      greeterConfigPath
      "--state"
      "${greeterStateDir}/last-session"
    ]
    ++ sessionDirArgs
    ++ lib.concatMap (e: [
      "--env"
      e
    ])
    cfg.greeter.session.environment
    ++ lib.optionals (cfg.greeter.session.command != "") [
      "--"
      "/bin/sh"
      "-c"
      cfg.greeter.session.command
    ];

  daemonArgs =
    [
      "--vt"
      (toString cfg.greeter.vt)
      "--service"
      "lys-login"
      "--greeter-user"
      "lys-greeter"
      "--compositor"
      greeterCompositorExe
    ]
    ++ lib.optionals (cfg.greeter.splashPackage != null) [
      "--splash"
      (lib.getExe' cfg.greeter.splashPackage "lys-splash")
    ]
    ++ lib.optionals (cfg.autologin.user != null) ["--autologin" cfg.autologin.user]
    ++ lib.optionals (cfg.autologin.session != null) ["--autologin-session" cfg.autologin.session]
    ++ ["--"]
    ++ greetArgs;

  passwordlessStack = ''
    auth     requisite pam_nologin.so
    auth     [success=ok default=ignore] ${config.systemd.package}/lib/security/pam_systemd_loadkey.so
    auth     required  pam_permit.so
    account  include   lys-login
    password include   lys-login
    session  include   lys-login
  '';

  # logind orders the greeter's session after systemd-user-sessions.service,
  # which systemd orders after network.target. A drop-in cannot take an
  # ordering away, so the unit is replaced, from the directory systemd reads
  # before /etc/systemd/system: drop-ins for it keep applying.
  userSessionsUnit = "systemd-user-sessions.service";
  userSessions = pkgs.runCommand userSessionsUnit {} ''
    sed '/^After=/s/ network\.target//' ${config.systemd.package}/example/systemd/system/${userSessionsUnit} > "$out"
  '';

  # Only a shutdown ends the sessions: a switch that drops or restarts the
  # unit runs this as well.
  endSessions = pkgs.writeShellScript "lys-login-end-sessions" ''
    systemctl=${config.systemd.package}/bin/systemctl
    if [ "$($systemctl is-system-running)" = stopping ]; then
      exec $systemctl stop 'session-*.scope' 'user@*.service'
    fi
  '';

  upgradeFailedUnit = "lys-login-upgrade-failed.service";

  userdbSocket = "systemd-userdbd.socket";

  upgradeScript = pkgs.writeShellScript "lys-login-upgrade" ''
    ${config.systemd.package}/bin/systemctl start ${userdbSocket}
    if said=$(${lib.escapeShellArgs ([(lib.getExe' cfg.package "lys-login-daemon") "upgrade" "--"] ++ daemonArgs)} 2>&1); then
      printf '%s\n' "$said"
      exit 0
    fi
    printf '%s\n' "$said" >&2
    if ${config.systemd.package}/bin/systemctl --quiet is-failed ${upgradeFailedUnit}; then
      ${config.systemd.package}/bin/systemctl reset-failed ${upgradeFailedUnit}
    fi
    ${config.systemd.package}/bin/systemd-run --quiet --wait --unit=${upgradeFailedUnit} \
      --description="lys-login's in-place upgrade failed; the old display manager keeps running" \
      ${pkgs.runtimeShell} -c 'printf "%s\n" "$1" >&2; exit 1' lys-login-upgrade "$said"
    exit 1
  '';
in {
  imports = [
    ../../nix/persistence.nix
    (lib.mkRemovedOptionModule ["programs" "lys-login" "lock" "pamService"] ''
      lock.enable declares the PAM service lys-shell's lock screen uses by
      default, ${lockService}, so the two always agree. To authenticate the
      unlock elsewhere, declare that service in security.pam.services and name
      it in lys-shell's login.lock.pam-service.
    '')
  ];

  options.programs.lys-login = {
    enable = lib.mkEnableOption ''
      lys-login on the PATH, the lock screen lys-shell starts (`lys-login
      lock`) for its lock triggers. `greeter.enable` installs it too'';

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-login;
      defaultText = lib.literalExpression "lys.packages.\${system}.lys-login";
      description = "The lys-login package: the greeter, the lock screen and the display manager.";
    };

    autologin = {
      user = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        description = ''
          Account the display manager logs in once per boot, before the first
          greeter, through the `lys-login-autologin` PAM service, which asks
          nothing. With full-disk encryption the passphrase typed at boot opens
          the login keyring when it is the keyring's password
          (`pam_systemd_loadkey`). After that user logs out the greeter shows.
        '';
      };
      session = lib.mkOption {
        type = lib.types.nullOr lib.types.str;
        default = null;
        description = "Session id the autologin starts (a session file's name, `-x11` for X11 ones); null takes the last session, else the first offered.";
      };
    };

    lock = {
      enable = lib.mkEnableOption ''
        a PAM service for the session lock. `lys-login lock` locks the session
        natively via `ext-session-lock-v1` (the `lock` CLI / logind `Lock`
        signal); authenticating the unlock needs a PAM service, which NixOS does
        not provide by default. This declares `${lockService}`, the service
        lys-shell's `login.lock.pam-service` names by default'';
    };

    greeter = {
      enable = lib.mkEnableOption ''
        the lys-login greeter: a login screen that shares the desktop/lock
        theme and lets the user pick a Wayland session, shown by
        `greeter.displayManager`; on login it starts the selected session
        (discovered from `greeter.session.dirs`)'';

      displayManager = lib.mkOption {
        type = lib.types.enum [
          "greetd"
          "lys-login"
        ];
        default = "lys-login";
        description = ''
          What runs the greeter. Both show it in the same lys-wm kiosk
          (`compositorPackage`). `lys-login` is lys-login's own display
          manager: a root daemon on `vt` that starts the session a user logs
          in to through PAM (the `lys-login` service), without greetd.
          `greetd` runs the kiosk as greetd's greeter, through
          {command}`lys-login kiosk`.
        '';
      };

      compositorPackage = lib.mkOption {
        type = lib.types.package;
        default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-wm;
        defaultText = lib.literalExpression "lys.packages.\${system}.lys-wm";
        example = lib.literalExpression "config.programs.lys-wm.package";
        description = "lys-wm, the kiosk compositor the greeter is shown in under either `displayManager`.";
      };

      splashPackage = lib.mkOption {
        type = lib.types.nullOr lib.types.package;
        default =
          if config.boot.lys-splash.enable or false
          then config.boot.lys-splash.package
          else null;
        defaultText = lib.literalExpression "if config.boot.lys-splash.enable then config.boot.lys-splash.package else null";
        example = lib.literalExpression "lys.packages.\${system}.lys-splash";
        description = ''
          lys-splash, when it is the boot splash: the `lys-login` display
          manager takes the screen from it without a blank frame. Its unit
          conflicts with `lys-splash-quit.service`, which then no target
          wants, so a switch does not stop the session; it deactivates the splash
          before lys-wm starts, and quits it with `--retain-splash` once the
          greeter's first frame is presented. It defaults to lys-splash's
          own package whenever `boot.lys-splash` is enabled; without it,
          lys-splash quits on its own and drops its frame, so the console's
          text, a LUKS password prompt included, shows until the greeter
          does.
        '';
      };

      vt = lib.mkOption {
        type = lib.types.ints.positive;
        default = 1;
        description = "Virtual terminal the `lys-login` display manager runs on.";
      };

      renderer = lib.mkOption {
        type = lib.types.enum [
          "auto"
          "software"
        ];
        default = "auto";
        description = ''
          Render path for the greeter and its compositor.

          `auto` sets nothing: lys-wm renders with Vulkan, so on a card
          without a Vulkan driver (a VM's virtio-gpu, say) it stops.
          `software` needs no GPU vendor driver at all: the greeter draws on
          the CPU (`LYS_UI_RENDERER=cpu`), and lys-wm renders with Vulkan on
          the CPU into the card's buffers (`LYS_WM_RENDERER=lavapipe`, set by
          wrapping `compositorPackage`; lavapipe shares them through
          {file}`/dev/udmabuf`, which systemd grants the seat's sessions). It
          reaches the greeter's compositor only, not the sessions it starts. Use `software` on VMs, headless-ish boxes, or
          any host where GPU init is unreliable and you would rather guarantee
          the login screen renders.
        '';
      };

      graphicsWrapper = lib.mkOption {
        type = lib.types.listOf lib.types.str;
        default = [];
        example = lib.literalExpression ''[ "''${pkgs.nixgl.nixGLIntel}/bin/nixGLIntel" ]'';
        description = ''
          Command prefix wrapping the whole greeter launch (lys-wm + greeter)
          under greetd; the `lys-login` display manager takes none. Unused on
          NixOS, where drivers come from {file}`/run/opengl-driver`.
          Its purpose is nixGL on non-NixOS hosts: set this to a nixGL wrapper so
          lys-wm and the greeter it starts find the host's GPU driver and run
          accelerated. Leave empty (with `renderer = "software"`) to skip the
          GPU entirely instead.
        '';
      };

      session = {
        dirs = lib.mkOption {
          type = lib.types.listOf lib.types.str;
          default = ["${config.services.displayManager.sessionData.desktops}/share/wayland-sessions"];
          defaultText = lib.literalExpression ''["''${config.services.displayManager.sessionData.desktops}/share/wayland-sessions"]'';
          description = ''
            Directories scanned for `*.desktop` Wayland session files to offer in
            the picker. Defaults to the aggregate NixOS sessions directory, which
            collects the session files of every installed Wayland compositor.
          '';
        };

        x11Dirs = lib.mkOption {
          type = lib.types.listOf lib.types.str;
          default = ["${config.services.displayManager.sessionData.desktops}/share/xsessions"];
          defaultText = lib.literalExpression ''["''${config.services.displayManager.sessionData.desktops}/share/xsessions"]'';
          description = ''
            Directories scanned for `*.desktop` X11 session files, offered with
            an "(X11)" label and launched through `startx` (greetd does not
            manage an X server itself, so `startx` must be on the session PATH —
            typically via `services.xserver.enable`). Set to `[]` to offer
            Wayland sessions only.
          '';
        };

        command = lib.mkOption {
          type = lib.types.str;
          default = "";
          example = lib.literalExpression ''"''${pkgs.niri}/bin/niri --session"'';
          description = ''
            Optional explicit fallback session, offered as a "Custom" entry in
            the picker (and the only session when `session.dirs` yields none).
            Usually unnecessary — installed compositors provide their own session
            files automatically.
          '';
        };

        environment = lib.mkOption {
          type = lib.types.listOf lib.types.str;
          default = [];
          example = ["LANG=C.UTF-8"];
          description = "Extra `KEY=value` environment entries for every session. `XDG_SESSION_TYPE` is set from the session's kind already; setting it here overrides that for X11 sessions too.";
        };
      };

      settings = lib.mkOption {
        type = yamlFormat.type;
        default = {};
        example = lib.literalExpression ''
          {
            styling.appearance = "dark";
            login.background-mode = "color";
            login.background-color = "#1e1e2e";
          }
        '';
        description = ''
          Theme/background/clock config written to {file}`/etc/lys-shell/config.yaml`
          and read by the greeter. Uses the full lys-shell config schema; the
          greeter honours `styling`, `login.*` (background, blur, clock, and
          `login.greeter` for the cursor, user list and power buttons), and
          `wallpaper`. Leave empty to use the
          built-in defaults.
        '';
      };
    };
  };

  config = lib.mkMerge [
    (lib.mkIf (cfg.enable || cfg.greeter.enable) {
      environment.systemPackages = [cfg.package];
      services.userdbd.enable = true;
    })

    (lib.mkIf cfg.lock.enable {
      # The lock surface authenticates the unlock against this PAM service.
      # The NixOS default stack (pam_unix password auth) is what an unlock
      # needs; enableGnomeKeyring additionally forwards the password to a
      # running gnome-keyring-daemon so unlocking the session also unlocks the
      # `login` keyring. That matters on autologin setups (e.g. greetd
      # initial_session straight into a locked compositor): no password is ever
      # typed at login, so the lock screen's unlock is the only PAM interaction that
      # can unlock the keyring — without this, secret-service clients (Chrome,
      # ...) prompt for the keyring password on first use every session. The
      # lines are `optional`, so with no keyring daemon running they no-op.
      # With lys-secrets' services.lys-secrets.enable the lock screen hands
      # the password to lys-secrets itself after the unlock, and the
      # gnome-keyring lines stay unused.
      security.pam.services.${lockService} = {
        enableGnomeKeyring = !(config.services.lys-secrets.enable or false);
        fprintAuth = false;
      };
    })

    (lib.mkIf (cfg.greeter.enable && cfg.greeter.displayManager == "greetd") {
      # greetd runs the kiosk as the unprivileged greeter user. mkDefault so an
      # explicit greetd config wins.
      services.greetd = {
        enable = true;
        settings.default_session.command = lib.mkDefault greeterCommand;
      };

      # greetd starts no root lys-login process, and the kiosk, as `greeter`,
      # can write neither /var/lib/lys-login/greeter nor /etc/lys-shell: a
      # root oneshot moves the login screen's changes lys-login kept beside the
      # system config (`/etc/lys-shell/runtime.yaml`) to the greeter's runtime
      # file before greetd starts the greeter that reads them.
      systemd.services.lys-login-migrate-greeter = {
        description = "move the login screen's changes to the greeter's runtime file";
        wantedBy = ["greetd.service"];
        before = ["greetd.service"];
        serviceConfig = {
          Type = "oneshot";
          RemainAfterExit = true;
          ExecStart = lib.escapeShellArgs [
            (lib.getExe' cfg.package "lys-login")
            "migrate-greeter"
            "--config"
            greeterConfigPath
            "--runtime"
            greeterRuntimePath
          ];
        };
      };

      # Persist the last-selected session. Owned by the greetd user (`greeter`)
      # so the greeter can write it; 0700 since only that user needs it.
      #
      # The hand-over frame is the other way round: greetd runs no lys-login
      # daemon, so nothing else makes the directory the greeter records the
      # frame in, and the session's own user reads it - hence 0755, owned by
      # the greeter.
      systemd.tmpfiles.rules = [
        (greeterStateRule "greeter")
        (handOverRule "greeter")
      ];
      programs.lys.persistence = [
        (greeterState "greeter")
        # The login screen's changes, which root applies with
        # `lys-login apply-config` and root's migrate-greeter oneshot moves
        # there: greetd runs no display manager for lys-settings to hand them
        # to, so they are the only writer's state and a root erased at boot
        # keeps them with this entry.
        {directory = builtins.dirOf greeterRuntimePath;}
      ];
      # lys-settings applies a change as root through pkexec here, which asks
      # polkit for the display manager's action
      # (dev.stubbe.lys.login.apply-config).
      security.polkit.enable = lib.mkDefault true;
      security.polkit.enablePkexecWrapper = lib.mkDefault true;
    })

    (lib.mkIf (cfg.greeter.enable && cfg.greeter.displayManager == "lys-login") {
      assertions = [
        {
          assertion = cfg.greeter.graphicsWrapper == [];
          message = ''programs.lys-login.greeter.graphicsWrapper wraps the greetd launch of the kiosk; the "lys-login" display manager does not run it. Leave graphicsWrapper empty.'';
        }
      ];
      services.displayManager.enable = true;
      users.users.lys-greeter = {
        isSystemUser = true;
        group = "lys-greeter";
        home = greeterStateDir;
      };
      users.groups.lys-greeter = {};
      services.gnome.at-spi2-core.enable = lib.mkDefault true;
      # One PAM service for both: the greeter's session (class greeter, no
      # authentication) and each login. startSession adds pam_systemd, which
      # registers both with logind on the seat and VT the daemon hands it.
      security.pam.services.lys-login = {
        startSession = true;
        fprintAuth = false;
      };
      security.polkit.enable = lib.mkDefault true;
      security.pam.services.lys-login-autologin.text = passwordlessStack;
      security.pam.services.lys-login-fingerprint.text = passwordlessStack;
      systemd.tmpfiles.rules = [(greeterStateRule "lys-greeter")];
      programs.lys.persistence = [
        (greeterState "lys-greeter")
        {directory = "/var/lib/lys-login";}
      ];
      systemd.defaultUnit = "graphical.target";
      systemd.services.lys-splash-quit = lib.mkIf (cfg.greeter.splashPackage != null && (config.boot.lys-splash.enable or false)) {
        wantedBy = lib.mkForce [];
      };
      systemd.services.lys-login = {
        description = "lys-login display manager";
        aliases = ["display-manager.service"];
        wantedBy = ["graphical.target"];
        wants = [userSessionsUnit userdbSocket];
        after =
          [
            userSessionsUnit
            userdbSocket
            "plymouth-quit-wait.service"
            "getty@tty${toString cfg.greeter.vt}.service"
          ]
          ++ lib.optionals (cfg.greeter.splashPackage != null) [
            "lys-splash-start.service"
            "lys-splash-quit.service"
          ];
        conflicts =
          ["getty@tty${toString cfg.greeter.vt}.service"]
          ++ lib.optional (cfg.greeter.splashPackage != null) "lys-splash-quit.service";
        onFailure = lib.optional (cfg.greeter.splashPackage != null) "lys-splash-quit.service";
        restartIfChanged = false;
        reloadIfChanged = true;
        serviceConfig =
          packagedService
          // {
            ExecStart = lib.escapeShellArgs ([(lib.getExe' cfg.package "lys-login-daemon") "run"] ++ daemonArgs);
            ExecReload = upgradeScript;
          };
      };
    })

    (lib.mkIf cfg.greeter.enable {
      assertions = [
        {
          assertion = cfg.greeter.session.dirs != [] || cfg.greeter.session.x11Dirs != [] || cfg.greeter.session.command != "";
          message = "programs.lys-login.greeter offers no session to log into: session.dirs and session.x11Dirs are empty and session.command is unset. Keep the default dirs, list a directory of session files, or set session.command.";
        }
        {
          assertion = cfg.autologin.user == null || cfg.greeter.displayManager == "lys-login";
          message = "programs.lys-login.autologin needs greeter.displayManager = \"lys-login\": under greetd, set greetd's initial_session instead.";
        }
      ];
      environment.etc."systemd/system.control/${userSessionsUnit}".source = userSessions;
      systemd.services.lys-login-network-hold = {
        description = "Keep the network until the user sessions have ended";
        wantedBy = ["multi-user.target"];
        after = ["network.target"];
        serviceConfig = {
          Type = "oneshot";
          RemainAfterExit = true;
          ExecStop = endSessions;
        };
      };
      # The greeter runs as a system user with no usable $HOME, so its theme config
      # lives system-wide. environment.etc files are world-readable (0444).
      environment.etc."lys-shell/config.yaml" = lib.mkIf (cfg.greeter.settings != {}) {
        source = yamlFormat.generate "lys-greeter-config.yaml" cfg.greeter.settings;
      };
    })
  ];
}
