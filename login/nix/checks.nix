{self, ...}: {
  perSystem = {
    lib,
    pkgs,
    ...
  }: let
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-login;
    fakeLysWm = pkgs.writeShellScriptBin "lys-wm" "";
    envLysWm = pkgs.writeShellScriptBin "lys-wm" ''echo "LYS_WM_RENDERER=''${LYS_WM_RENDERER-} LYS_UI_RENDERER=''${LYS_UI_RENDERER-}"'';
    compositorIn = command: lib.head (lib.splitString " " (lib.last (lib.splitString " --compositor " command)));
    softwareRenders = what: compositor: ''
      [ "$(${compositor "software"})" = "LYS_WM_RENDERER=lavapipe LYS_UI_RENDERER=cpu" ] || { echo "renderer = software leaves ${what}'s lys-wm on Vulkan or the greeter on the GPU" >&2; exit 1; }
      [ "$(${compositor "auto"})" = "LYS_WM_RENDERER= LYS_UI_RENDERER=" ] || { echo "renderer = auto forces a software path on ${what}'s lys-wm" >&2; exit 1; }
    '';
    greetdSystem = greeter: greeterSystem ({displayManager = "greetd";} // greeter);
    greetdCommand = greeter: (greetdSystem greeter).services.greetd.settings.default_session.command;
    greeterSystemWith = extra: greeter:
      (pkgs.nixos {
        imports = [self.nixosModules.lys-login extra];
        programs.lys-login.greeter = {enable = true;} // greeter;
        boot.loader.grub.enable = false;
        fileSystems."/" = {
          device = "nodev";
          fsType = "tmpfs";
        };
        system.stateVersion = lib.trivial.release;
      }).config;
    greeterSystem = greeterSystemWith {};
    daemonSystem = greeter:
      greeterSystem ({
          displayManager = "lys-login";
          compositorPackage = fakeLysWm;
        }
        // greeter);
    lockSystem = lock:
      (pkgs.nixos {
        imports = [self.nixosModules.lys-login];
        programs.lys-login.lock = lock;
        boot.loader.grub.enable = false;
        fileSystems."/" = {
          device = "nodev";
          fsType = "tmpfs";
        };
        system.stateVersion = lib.trivial.release;
      }).config;
    shellLockDefault = (lib.importJSON ../../shell/schema/lys-shell-config.schema.json)."$defs".LoginLockConfig.properties.pam-service.default;
    failedAssertions = system: map (a: a.message) (lib.filter (a: !a.assertion) system.assertions);
  in {
    checks =
      lib.optionalAttrs pkgs.stdenv.hostPlatform.isx86_64 (let
        vm = import ./tests/vm.nix {inherit pkgs lib;};
        args = {inherit pkgs lib self vm;};
        greeter = import ./tests/greeter.nix args;
      in {
        vms-greeter = greeter "greeter" ["login" "handover" "accessibility" "late_monitor"];
        # The keyboard and keyring scenarios are their own check: they share
        # nothing with the login screen's, and a single boot for all eight made
        # this VM the longest job in CI (#105).
        vms-keyboard = greeter "keyboard" ["x11_session" "keyboard_german" "keyboard_switching" "keyring" "no_keyring"];
        vms-sessions = greeter "sessions" ["lock" "rekey" "switch" "upgrade"];
        vms-greetd = import ./tests/greetd.nix args;
        vms-autologin = import ./tests/autologin.nix args;
      })
      // {
        upgrade-unit = let
          system = daemonSystem {session.environment = ["A=b c"];};
          unit = system.systemd.services.lys-login;
          unitFile = "${system.systemd.units."lys-login.service".unit}/lys-login.service";
          daemonArgs = lib.last (lib.splitString " run " unit.serviceConfig.ExecStart);
        in
          pkgs.runCommand "lys-login-upgrade-unit" {} ''
            for unit in ${unitFile} ${../resources/lys-login.service}; do
              grep -qxF Type=notify "$unit" || { echo "$unit does not start the daemon as Type=notify, so systemd holds or races its start" >&2; exit 1; }
            done
            for key in SyslogIdentifier Restart RestartSec KeyringMode IgnoreSIGPIPE SendSIGHUP TimeoutStopSec; do
              [ "$(grep "^$key=" ${unitFile})" = "$(grep "^$key=" ${../resources/lys-login.service})" ] || { echo "the NixOS unit's $key differs from the packaged unit's" >&2; exit 1; }
            done
            ${lib.optionalString (!unit.reloadIfChanged) ''echo "a switch does not reload the changed unit" >&2; exit 1''}
            ${lib.optionalString unit.restartIfChanged ''echo "a switch may restart the display manager under a session" >&2; exit 1''}
            grep -qF -- ${lib.escapeShellArg " upgrade -- ${daemonArgs} "} ${unit.serviceConfig.ExecReload} || { echo "ExecReload upgrades to other arguments than ExecStart runs with" >&2; exit 1; }
            touch "$out"
          '';
        splash-unit = let
          splash = pkgs.writeShellScriptBin "lys-splash" "";
          unit = splashPackage: (daemonSystem {inherit splashPackage;}).systemd.services.lys-login;
          handsOver = u:
            lib.elem "lys-splash-quit.service" u.conflicts
            && lib.elem "lys-splash-quit.service" u.onFailure
            && lib.all (s: lib.elem s u.after) ["lys-splash-start.service" "lys-splash-quit.service"]
            # The leave fade is the greeter worker's, run beside the PAM open and
            # waited for before the compositor starts, not a step in front of the
            # daemon (#711).
            && !(u.serviceConfig ? ExecStartPre)
            && lib.hasInfix (builtins.unsafeDiscardStringContext "--splash ${lib.getExe splash} ") (builtins.unsafeDiscardStringContext u.serviceConfig.ExecStart);
          touchesSplash = u:
            lib.any (s: lib.hasInfix "lys-splash" (builtins.unsafeDiscardStringContext s)) (u.conflicts ++ u.after ++ u.onFailure ++ [u.serviceConfig.ExecStart (u.serviceConfig.ExecStartPre or "")]);
          splashSystem = enable:
            greeterSystemWith {
              imports = [self.nixosModules.lys-splash];
              boot.lys-splash = {
                inherit enable;
                package = splash;
              };
            } {
              displayManager = "lys-login";
              compositorPackage = fakeLysWm;
            };
          withSplash = enable: (splashSystem enable).systemd.services.lys-login;
          quitWantedBy = (splashSystem true).systemd.services.lys-splash-quit.wantedBy;
        in
          pkgs.runCommand "lys-login-splash-unit" {} ''
            ${lib.optionalString (!handsOver (unit splash)) ''echo "with splashPackage the unit does not take the screen from lys-splash" >&2; exit 1''}
            ${lib.optionalString (touchesSplash (unit null)) ''echo "without splashPackage the unit names lys-splash" >&2; exit 1''}
            ${lib.optionalString (!handsOver (withSplash true)) ''echo "with boot.lys-splash enabled and no splashPackage set, the unit does not take the screen from lys-splash" >&2; exit 1''}
            ${lib.optionalString (touchesSplash (withSplash false)) ''echo "with boot.lys-splash imported but off, the unit names lys-splash" >&2; exit 1''}
            ${lib.optionalString (quitWantedBy != []) ''echo "lys-splash-quit.service, which stops the display manager, is wanted by ${toString quitWantedBy}: a switch starts it and ends the session" >&2; exit 1''}
            touch "$out"
          '';
        greeter-sessions-assertion = let
          rejects = session: lib.any (lib.hasInfix "offers no session to log into") (failedAssertions (daemonSystem {inherit session;}));
        in
          pkgs.runCommand "lys-login-greeter-sessions-assertion" {} ''
            ${lib.optionalString (!rejects {
              dirs = [];
              x11Dirs = [];
            }) ''echo "no session dirs and no session.command passed evaluation" >&2; exit 1''}
            ${lib.optionalString (rejects {}) ''echo "the default session dirs were rejected" >&2; exit 1''}
            ${lib.optionalString (rejects {
              dirs = [];
              x11Dirs = [];
              command = "niri --session";
            }) ''echo "session.command alone was rejected" >&2; exit 1''}
            ${lib.optionalString (rejects {
              dirs = [];
              x11Dirs = ["/x"];
            }) ''echo "x11Dirs alone was rejected" >&2; exit 1''}
            touch "$out"
          '';
        greetd-software-render = let
          compositor = renderer:
            compositorIn (greetdCommand {
              inherit renderer;
              compositorPackage = envLysWm;
            });
        in
          pkgs.runCommand "lys-login-greetd-software-render" {} ''
            ${lib.optionalString (failedAssertions (greetdSystem {renderer = "software";}) != []) ''echo "renderer = software failed evaluation under greetd" >&2; exit 1''}
            ${softwareRenders "greetd" compositor}
            touch "$out"
          '';
        daemon-software-render = let
          system = renderer:
            daemonSystem {
              inherit renderer;
              compositorPackage = envLysWm;
            };
          compositor = renderer: compositorIn (system renderer).systemd.services.lys-login.serviceConfig.ExecStart;
          rejects = greeter: needle: lib.any (lib.hasInfix needle) (failedAssertions (daemonSystem greeter));
        in
          pkgs.runCommand "lys-login-daemon-software-render" {} ''
            ${lib.optionalString (failedAssertions (system "software") != []) ''echo "renderer = software failed evaluation under the lys-login display manager" >&2; exit 1''}
            ${softwareRenders "the daemon" compositor}
            ${lib.optionalString (!rejects {graphicsWrapper = ["nixGL"];} "greeter.graphicsWrapper") ''echo "a graphicsWrapper passed evaluation under the lys-login display manager" >&2; exit 1''}
            ${lib.optionalString (rejects {} "greeter.graphicsWrapper") ''echo "the default graphicsWrapper was rejected" >&2; exit 1''}
            touch "$out"
          '';
        fingerprint-pam = let
          system =
            greeterSystemWith {
              services.fprintd.enable = true;
              programs.lys-login.lock.enable = true;
            } {
              displayManager = "lys-login";
              compositorPackage = fakeLysWm;
            };
          pamText = service: system.security.pam.services.${service}.text;
          fingerprint = pamText "lys-login-fingerprint";
        in
          pkgs.runCommand "lys-login-fingerprint-pam" {} ''
            ${lib.optionalString (!lib.hasInfix "pam_fprintd" (pamText "login")) ''echo "services.fprintd.enable puts no pam_fprintd in the login stack, so this check proves nothing" >&2; exit 1''}
            ${lib.optionalString (lib.hasInfix "pam_fprintd" (pamText "lys-login")) ''echo "the lys-login password stack waits on pam_fprintd before the password" >&2; exit 1''}
            ${lib.optionalString (lib.hasInfix "pam_fprintd" (pamText shellLockDefault)) ''echo "the lock screen's password stack waits on pam_fprintd, though the lock screen scans for a fingerprint itself" >&2; exit 1''}
            ${lib.optionalString (lib.hasInfix "pam_fprintd" fingerprint || lib.hasInfix "pam_unix" fingerprint) ''echo "lys-login-fingerprint authenticates again after the daemon verified the fingerprint" >&2; exit 1''}
            ${lib.optionalString (!lib.hasInfix "pam_permit.so" fingerprint || !lib.hasInfix "pam_nologin.so" fingerprint || !lib.hasInfix "pam_systemd_loadkey.so" fingerprint) ''echo "lys-login-fingerprint is not nologin, the disk key, then permit" >&2; exit 1''}
            ${lib.optionalString (!lib.hasInfix "account  include   lys-login" fingerprint || !lib.hasInfix "session  include   lys-login" fingerprint) ''echo "lys-login-fingerprint skips the account or session stack of lys-login" >&2; exit 1''}
            touch "$out"
          '';
        # lock.enable declares the very service lys-shell's lock screen
        # authenticates against when its config names none, so the user writes
        # neither; the name is no option that could tell them apart.
        lock-pam-service = let
          services = lock: (lockSystem lock).security.pam.services;
          declared = services {enable = true;};
          removed = lib.any (lib.hasInfix "pamService") (failedAssertions (lockSystem {
            enable = true;
            pamService = "elsewhere";
          }));
        in
          pkgs.runCommand "lys-login-lock-pam-service" {} ''
            ${lib.optionalString (!(declared ? ${shellLockDefault})) ''echo "lock.enable does not declare ${shellLockDefault}, the service lys-shell's lock screen uses by default" >&2; exit 1''}
            ${lib.optionalString (!(lib.hasInfix "pam_unix" (declared.${shellLockDefault}.text or ""))) ''echo "${shellLockDefault} does not check the password with pam_unix" >&2; exit 1''}
            ${lib.optionalString ((services {enable = false;}) ? ${shellLockDefault}) ''echo "without lock.enable the module still declares ${shellLockDefault}" >&2; exit 1''}
            ${lib.optionalString (!removed) ''echo "lock.pamService still names a service lys-shell does not use" >&2; exit 1''}
            touch "$out"
          '';
        default-display-manager = let
          system = greeterSystem {};
          greetd = greetdSystem {};
          greetdRunsKioskIn = compositor: greeter:
            lib.hasInfix
            (builtins.unsafeDiscardStringContext "/bin/lys-login kiosk --compositor ${lib.getExe' compositor "lys-wm"} -- ")
            (builtins.unsafeDiscardStringContext (greetdCommand greeter));
          runsDaemonIn = compositor: sys:
            lib.hasInfix
            (builtins.unsafeDiscardStringContext "/bin/lys-login-daemon run --vt 1 --service lys-login --greeter-user lys-greeter --compositor ${lib.getExe' compositor "lys-wm"} ")
            (builtins.unsafeDiscardStringContext sys.systemd.services.lys-login.serviceConfig.ExecStart);
          defaultCompositor = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-wm;
        in
          pkgs.runCommand "lys-login-default-display-manager" {} ''
            ${lib.optionalString (failedAssertions system != []) ''echo "greeter.enable alone fails an assertion" >&2; exit 1''}
            ${lib.optionalString (!(system.systemd.services ? lys-login) || !(runsDaemonIn defaultCompositor system)) ''echo "greeter.enable alone does not run the lys-login daemon in the flake's lys-wm" >&2; exit 1''}
            ${lib.optionalString system.services.greetd.enable ''echo "greeter.enable alone enabled greetd" >&2; exit 1''}
            ${lib.optionalString (!(runsDaemonIn fakeLysWm (daemonSystem {}))) ''echo "compositorPackage does not reach the daemon" >&2; exit 1''}
            ${lib.optionalString (!greetd.services.greetd.enable || greetd.systemd.services ? lys-login) ''echo "displayManager = greetd does not run greetd instead of the daemon" >&2; exit 1''}
            ${lib.optionalString (!(greetdRunsKioskIn defaultCompositor {})) ''echo "greetd does not run lys-login kiosk in the flake's lys-wm" >&2; exit 1''}
            ${lib.optionalString (!(greetdRunsKioskIn fakeLysWm {compositorPackage = fakeLysWm;})) ''echo "compositorPackage does not reach greetd's kiosk" >&2; exit 1''}
            ${lib.optionalString (!system.security.polkit.enable) ''echo "the lys-login daemon runs without polkit, which authorizes apply-config" >&2; exit 1''}
            ${lib.optionalString (!greetd.security.polkit.enable || !greetd.security.polkit.enablePkexecWrapper) ''echo "greetd runs without the pkexec wrapper lys-settings applies a login screen change with" >&2; exit 1''}
            touch "$out"
          '';
        # The sessions of the greeter and of every login start after
        # systemd-user-sessions.service, which must not wait for the network.
        network-wait = let
          unitName = "systemd-user-sessions.service";
          etc = system: system.environment.etc."systemd/system.control/${unitName}";
          upstream = "${pkgs.systemd}/example/systemd/system/${unitName}";
        in
          pkgs.runCommand "lys-login-network-wait" {} ''
            grep -q '^After=.*network' ${upstream} || { echo "systemd's own ${unitName} does not wait for the network, so the module need not replace it" >&2; exit 1; }
            for unit in ${(etc (daemonSystem {})).source} ${(etc (greetdSystem {})).source}; do
              if grep network "$unit"; then echo "$unit waits for the network" >&2; exit 1; fi
              diff <(sed 's/ network\.target//' ${upstream}) "$unit" || { echo "$unit differs from systemd's in more than the network" >&2; exit 1; }
            done
            ${lib.optionalString ((lockSystem {enable = true;}).environment.etc ? "systemd/system.control/${unitName}") ''echo "without the greeter the module still replaces ${unitName}" >&2; exit 1''}
            touch "$out"
          '';
        # greetd starts no root lys-login process, and its greeter cannot write
        # the runtime file or unlink an old one in /etc: a root oneshot moves
        # the login screen's changes before greetd reads them.
        greetd-migrate-greeter = let
          unit = (greetdSystem {}).systemd.services.lys-login-migrate-greeter;
          daemon = (daemonSystem {}).systemd.services;
        in
          pkgs.runCommand "lys-login-greetd-migrate-greeter" {} ''
            ${lib.optionalString (unit.serviceConfig.Type != "oneshot") ''echo "the greetd migration is not a oneshot" >&2; exit 1''}
            ${lib.optionalString (!lib.elem "greetd.service" unit.wantedBy) ''echo "nothing starts the greetd migration" >&2; exit 1''}
            ${lib.optionalString (!lib.elem "greetd.service" unit.before) ''echo "greetd starts its greeter before the login screen's changes are moved" >&2; exit 1''}
            ${lib.optionalString (!lib.hasInfix "lys-login migrate-greeter --config /etc/lys-shell/config.yaml --runtime /var/lib/lys-login/greeter/runtime.yaml" (builtins.unsafeDiscardStringContext unit.serviceConfig.ExecStart)) ''echo "greetd does not move the login screen's changes with lys-login migrate-greeter: ${unit.serviceConfig.ExecStart}" >&2; exit 1''}
            ${lib.optionalString (daemon ? lys-login-migrate-greeter) ''echo "the lys-login display manager starts the migrate-greeter oneshot, though its daemon migrates at start" >&2; exit 1''}
            touch "$out"
          '';
        # The package wraps the binary with the libraries it dlopens, libpam
        # above all.
        package = pkgs.runCommand "lys-login-package" {} ''
          for program in lys-login lys-login-daemon; do
            grep -q "${lib.getLib pkgs.pam}/lib" ${pkg}/bin/$program || { echo "$program lacks libpam on its library path" >&2; exit 1; }
            grep -q "${pkgs.xkeyboard-config}/share/X11/xkb" ${pkg}/bin/.$program-wrapped || { echo "$program lacks the keyboard data path" >&2; exit 1; }
          done
          grep -q '<action id="dev.stubbe.lys.login.apply-config">' ${pkg}/share/polkit-1/actions/dev.stubbe.lys.login.policy || { echo "lys-login does not install its polkit action" >&2; exit 1; }
          grep -q 'org.freedesktop.policykit.exec.path">${pkg}/bin/lys-login<' ${pkg}/share/polkit-1/actions/dev.stubbe.lys.login.policy || { echo "the apply-config action names no program, so pkexec asks for its own action instead" >&2; exit 1; }
          touch "$out"
        '';
      };
  };
}
