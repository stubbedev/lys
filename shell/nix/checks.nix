{ self, inputs, ... }:
{
  perSystem =
    {
      pkgs,
      lib,
      lysGo,
      ...
    }:
    let
      pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-shell;
      nixosWithModules =
        modules:
        (inputs.nixpkgs.lib.nixosSystem {
          modules = [
            self.nixosModules.lys-shell
            {
              nixpkgs.hostPlatform = pkgs.stdenv.hostPlatform.system;
              system.stateVersion = "26.05";
              programs.lys-shell.enable = true;
            }
          ]
          ++ modules;
        }).config;
      nixosWith = shell: nixosWithModules [ { programs.lys-shell = shell; } ];
      homeWithModules =
        modules:
        (lib.evalModules {
          modules = [
            (import ./hm-module.nix self)
            {
              config._module.args = { inherit pkgs; };
              options = {
                assertions = lib.mkOption {
                  type = lib.types.listOf lib.types.anything;
                  default = [ ];
                };
                home.packages = lib.mkOption { type = lib.types.listOf lib.types.package; };
                systemd = lib.mkOption { type = lib.types.anything; };
                xdg = lib.mkOption { type = lib.types.anything; };
                wayland.systemd.target = lib.mkOption {
                  type = lib.types.str;
                  default = "graphical-session.target";
                };
              };
              config.programs.lys-shell.enable = true;
            }
          ]
          ++ modules;
        }).config;
      homeWith = shell: homeWithModules [ { programs.lys-shell = shell; } ];
      notificationsActivation = import ./notifications-activation.nix pkg;
    in
    {
      checks =
        lib.optionalAttrs pkgs.stdenv.hostPlatform.isx86_64 {
          lys-shell-hyprland-vms = pkgs.callPackage ../tests/hyprland-vm.nix {
            inherit self lysGo;
          };
        }
        // {
          # Every wrapped binary finds the Vulkan loader: lys-ui renders on
          # the GPU through it and silently stays on the CPU without it, and
          # NixOS has no global library path to fall back on.
          # The modules install the settings app unless told not to. On NixOS
          # the app comes with the accounts service its Users page changes
          # accounts through: the D-Bus activation file the package carries
          # names lys-users.service, so the package without the unit fails
          # every change with "unknown unit". Importing the settings module
          # beside the shell's is the same configuration.
          lys-shell-settings-app =
            let
              settingsPkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-settings;
              nixosConfig = enable: nixosWith { settingsApp.enable = enable; };
              nixos = enable: (nixosConfig enable).environment.systemPackages;
              home = enable: (homeWith { settingsApp.enable = enable; }).home.packages;
              has = packages: lib.elem settingsPkg packages;
              usersService =
                config:
                lib.elem settingsPkg config.systemd.packages
                && lib.elem settingsPkg config.services.dbus.packages
                && config.systemd.services ? lys-users;
              alongside = nixosWithModules [
                self.nixosModules.lys-settings
                { programs.lys-settings.enable = true; }
              ];
            in
            pkgs.runCommand "lys-shell-settings-app" { } ''
              ${lib.optionalString (!has (nixos true)) "echo 'NixOS: enabled, and not installed' >&2; exit 1"}
              ${lib.optionalString (has (nixos false)) "echo 'NixOS: disabled, and installed' >&2; exit 1"}
              ${lib.optionalString (!usersService (nixosConfig true)) "echo 'NixOS: enabled, without the accounts service' >&2; exit 1"}
              ${lib.optionalString (usersService (nixosConfig false)) "echo 'NixOS: disabled, and the accounts service installed' >&2; exit 1"}
              ${lib.optionalString (!usersService alongside) "echo 'NixOS: with the settings module imported too, no accounts service' >&2; exit 1"}
              ${lib.optionalString (!has (home true)) "echo 'home-manager: enabled, and not installed' >&2; exit 1"}
              ${lib.optionalString (has (home false)) "echo 'home-manager: disabled, and installed' >&2; exit 1"}
              touch $out
            '';
          # The modules bring lysctl, which the bar's default clicks run,
          # unless its own option turns it off.
          lys-shell-ctl =
            let
              ctl = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-ctl;
              off = {
                programs.lys-ctl.enable = false;
              };
              nixos = modules: lib.elem ctl (nixosWithModules modules).environment.systemPackages;
              home = modules: lib.elem ctl (homeWithModules modules).home.packages;
            in
            pkgs.runCommand "lys-shell-ctl" { } ''
              ${lib.optionalString (!nixos [ ]) "echo 'NixOS: lysctl is not installed' >&2; exit 1"}
              ${lib.optionalString (nixos [ off ]) "echo 'NixOS: turned off, and lysctl installed' >&2; exit 1"}
              ${lib.optionalString (!home [ ]) "echo 'home-manager: lysctl is not installed' >&2; exit 1"}
              ${lib.optionalString (home [ off ]) "echo 'home-manager: turned off, and lysctl installed' >&2; exit 1"}
              touch $out
            '';
          # A declared VPN profile is the keyfile the network dropdown would
          # write, under a UUID the attribute name alone fixes; a protocol
          # lys-shell cannot sign in to, a profile without NetworkManager or a
          # name that is no file name fails the evaluation. A gateway and a
          # username read from files at run time render the same keyfile and
          # never reach the store; a file that is missing or not one line
          # fails the service with its path and writes nothing for its profile.
          lys-shell-vpn-profiles =
            let
              work = {
                protocol = "gp";
                gateway = "vpn.example.com";
                username = "DOMAIN\\me";
              };
              withProfiles =
                networkmanager: profiles:
                nixosWithModules [
                  {
                    networking.networkmanager.enable = networkmanager;
                    programs.lys-shell.vpn.profiles = profiles;
                  }
                ];
              service = config: config.systemd.services.lys-shell-vpn-profiles;
              declared = config: (service config).environment.LYS_SHELL_VPN_PROFILES;
              secrets = "/proc/self/cwd/secrets";
              secretGateway = "gw.lys-secret.invalid";
              secretUsername = "DOMAIN\\lys-secret-user";
              fromFiles = nixosWithModules [
                {
                  networking.networkmanager = {
                    enable = true;
                    package = pkgs.writeShellScriptBin "nmcli" ''echo "$*" >>"$NMCLI_LOG"'';
                  };
                  programs.lys-shell.vpn.profiles = {
                    work = {
                      protocol = "gp";
                      gatewayFile = "${secrets}/gateway";
                      usernameFile = "${secrets}/username";
                    };
                    lab = {
                      protocol = "anyconnect";
                      gateway = "lab.example.com";
                    };
                  };
                }
              ];
              fromStrings = withProfiles true {
                work = {
                  protocol = "gp";
                  gateway = secretGateway;
                  username = secretUsername;
                };
              };
              fromFilesClosure = pkgs.closureInfo {
                rootPaths = [
                  (declared fromFiles)
                  (service fromFiles).serviceConfig.ExecStart
                ];
              };
              fileBacked = work: removeAttrs work [ "gateway" ] // { gatewayFile = "/run/secrets/gateway"; };
              accepted = withProfiles true {
                inherit work;
                lab = {
                  name = "Lab VPN";
                  protocol = "anyconnect";
                  gateway = "lab.example.com";
                  sso = true;
                };
              };
              moved = withProfiles true {
                work = work // {
                  name = "Work";
                  gateway = "vpn2.example.com";
                };
              };
              failed =
                config:
                builtins.filter (lib.hasInfix "programs.lys-shell") (
                  map (a: a.message) (builtins.filter (a: !a.assertion) config.assertions)
                );
              evaluates =
                config:
                (builtins.tryEval (builtins.deepSeq config.programs.lys-shell.vpn.profiles (declared config))).success;
              plugins = config: map (p: p.name) config.networking.networkmanager.plugins;
              openconnectPlugin = pkgs.networkmanager-openconnect.name;
              expectedWork = pkgs.writeText "work.nmconnection" ''
                [connection]
                autoconnect=false
                id=work
                type=vpn
                uuid=1e329d61-cb3a-8930-8a57-31e68c646038

                [ipv4]
                method=auto

                [ipv6]
                method=auto

                [vpn]
                cookie-flags=2
                enable_csd_trojan=no
                gateway=vpn.example.com
                gateway-flags=2
                gwcert-flags=2
                lys-shell-username=DOMAIN\\me
                persistent=true
                protocol=gp
                service-type=org.freedesktop.NetworkManager.openconnect
              '';
              fail = message: "{ echo ${lib.escapeShellArg message} >&2; exit 1; }";
              vpnKeyfile = import ./vpn-keyfile.nix lib;
            in
            pkgs.runCommand "lys-shell-vpn-profiles" { } ''
              cmp ${expectedWork} ${declared accepted}/lys-shell-vpn-work.nmconnection
              lab=${declared accepted}/lys-shell-vpn-lab.nmconnection
              grep -qx 'id=Lab VPN' "$lab"
              grep -qx 'protocol=anyconnect' "$lab"
              grep -qx 'lys-shell-sso=yes' "$lab"
              if grep -q '^lys-shell-username=' "$lab"; then ${fail "a profile without a username writes one"}; fi
              if grep -q '^lys-shell-sso=' ${declared accepted}/lys-shell-vpn-work.nmconnection; then ${fail "a profile without sso asks for the browser"}; fi
              [ "$(ls ${declared accepted})" = "$(printf 'lys-shell-vpn-lab.nmconnection\nlys-shell-vpn-work.nmconnection')" ] || ${fail "the declared profiles are not exactly the two declared"}
              moved=${declared moved}/lys-shell-vpn-work.nmconnection
              grep -qx 'uuid=1e329d61-cb3a-8930-8a57-31e68c646038' "$moved" || ${fail "a new name or gateway changed the UUID the sign-in cache is keyed by"}
              grep -qx 'gateway=vpn2.example.com' "$moved"
              grep -qx 'id=Work' "$moved"
              ${lib.optionalString (!lib.elem openconnectPlugin (plugins accepted)) (fail "declared profiles, and no openconnect plugin")}
              ${lib.optionalString (lib.elem openconnectPlugin (plugins (withProfiles true { }))) (fail "no profiles, and the openconnect plugin installed")}
              ${lib.optionalString (failed accepted != [ ]) (fail "a valid declaration fails: ${toString (failed accepted)}")}
              ${lib.optionalString (!evaluates (withProfiles true { work = work // { protocol = "gp"; }; })) (fail "a gp profile does not evaluate")}
              ${lib.optionalString (evaluates (withProfiles true { work = work // { protocol = "ssh"; }; })) (fail "a protocol lys-shell cannot sign in to evaluates")}
              ${lib.optionalString (evaluates (withProfiles true { work = work // { gateway = "vpn.example.com\n"; }; })) (fail "a gateway spanning lines evaluates")}
              ${lib.optionalString (failed fromFiles != [ ]) (fail "a declaration from files fails: ${toString (failed fromFiles)}")}
              ${lib.optionalString (!evaluates (withProfiles true { work = fileBacked work; })) (fail "a gatewayFile does not evaluate")}
              ${lib.optionalString (
                !lib.any (lib.hasInfix ''"work" needs exactly one of gateway and gatewayFile'') (failed (withProfiles true { work = fileBacked work // { inherit (work) gateway; }; }))
              ) (fail "a gateway and a gatewayFile evaluate")}
              ${lib.optionalString (
                !lib.any (lib.hasInfix ''"work" needs exactly one of gateway and gatewayFile'') (failed (withProfiles true { work = removeAttrs work [ "gateway" ]; }))
              ) (fail "a profile without a gateway evaluates")}
              ${lib.optionalString (
                !lib.any (lib.hasInfix ''"work" sets both username and usernameFile'') (failed (withProfiles true { work = work // { usernameFile = "/run/secrets/username"; }; }))
              ) (fail "a username and a usernameFile evaluate")}
              ${lib.optionalString (evaluates (withProfiles true { work = fileBacked work // { gatewayFile = "secrets/gateway"; }; })) (fail "a relative gatewayFile evaluates")}
              ${lib.optionalString (evaluates (withProfiles true { work = fileBacked work // { gatewayFile = "${pkgs.writeText "gateway" "vpn.example.com"}"; }; })) (fail "a gatewayFile in the store evaluates")}
              ${lib.optionalString (evaluates (withProfiles true { work = fileBacked work // { gatewayFile = "/run/secrets/gate\nway"; }; })) (fail "a gatewayFile spanning lines evaluates")}
              ${lib.optionalString (
                !lib.any (lib.hasInfix "networking.networkmanager.enable") (failed (withProfiles false { inherit work; }))
              ) (fail "profiles without NetworkManager evaluate")}
              ${lib.optionalString (
                !lib.any (lib.hasInfix "names a file") (failed (withProfiles true { "my vpn" = work; }))
              ) (fail "a profile name that is no file name evaluates")}

              grep -qxF 'gateway=${vpnKeyfile.fromFile}${secrets}/gateway' ${declared fromFiles}/lys-shell-vpn-work.nmconnection || ${fail "the declared profile does not name the gatewayFile"}
              grep -qxF 'lys-shell-username=${vpnKeyfile.fromFile}${secrets}/username' ${declared fromFiles}/lys-shell-vpn-work.nmconnection || ${fail "the declared profile does not name the usernameFile"}
              searched=0
              grep -rlF -e ${secretGateway} -e lys-secret-user $(cat ${fromFilesClosure}/store-paths) || searched=$?
              [ "$searched" -eq 1 ] || ${fail "a value read from a file is in the store, or the store could not be searched"}
              grep -rqF ${secrets}/gateway $(cat ${fromFilesClosure}/store-paths) || ${fail "the store does not name the gatewayFile"}

              mkdir connections state secrets
              export LYS_SHELL_VPN_PROFILES=${declared fromFiles}
              export LYS_SHELL_VPN_CONNECTIONS=$PWD/connections STATE_DIRECTORY=$PWD/state NMCLI_LOG=$PWD/nmcli.log
              run=${(service fromFiles).serviceConfig.ExecStart}
              written=connections/lys-shell-vpn-work.nmconnection
              refused() {
                if "$run" >out 2>err; then echo "the service accepted $1" >&2; exit 1; fi
                grep -qF "${secrets}/$2" err || { cat err >&2; echo "refusing $1 does not name ${secrets}/$2" >&2; exit 1; }
                if grep -qF lys-secret err; then echo "refusing $1 prints the value" >&2; exit 1; fi
              }

              printf '%s\n' ${lib.escapeShellArg secretUsername} >secrets/username
              refused "a missing gatewayFile" gateway
              [ -e connections/lys-shell-vpn-lab.nmconnection ] || ${fail "a missing gatewayFile kept the other profiles from being written"}
              grep -qx "connection load $PWD/connections/lys-shell-vpn-lab.nmconnection" nmcli.log || ${fail "the other profiles were not loaded"}
              printf '%s\n%s\n' ${secretGateway} ${secretGateway} >secrets/gateway
              refused "a gatewayFile of two lines" gateway
              printf ' %s\n' ${secretGateway} >secrets/gateway
              refused "a gatewayFile with surrounding whitespace" gateway
              : >secrets/gateway
              refused "an empty gatewayFile" gateway
              printf '%s\0\n' ${secretGateway} >secrets/gateway
              refused "a gatewayFile holding a NUL byte" gateway
              [ ! -e "$written" ] || ${fail "an invalid gatewayFile wrote a profile"}
              [ ! -e state/lys-shell-vpn-work.nmconnection ] || ${fail "an invalid gatewayFile recorded the profile"}

              printf '%s\n' ${secretGateway} >secrets/gateway
              "$run"
              cmp ${declared fromStrings}/lys-shell-vpn-work.nmconnection "$written" || ${fail "a profile from files is not the profile from the same strings"}
              cmp "$written" state/lys-shell-vpn-work.nmconnection || ${fail "the written profile is not recorded"}
              printf '%s' gw2.lys-secret.invalid >secrets/gateway
              "$run"
              grep -qx 'gateway=gw2.lys-secret.invalid' "$written" || ${fail "a changed gatewayFile did not update the unedited profile"}
              cp "$written" before
              mv secrets/username username
              printf '%s\n' gw3.lys-secret.invalid >secrets/gateway
              refused "a missing usernameFile" username
              cmp before "$written" || ${fail "a missing usernameFile changed the written profile"}
              cmp before state/lys-shell-vpn-work.nmconnection || ${fail "a missing usernameFile changed the record"}
              mv username secrets/username
              sed -i 's/^lys-shell-username=.*/lys-shell-username=edited/' "$written"
              "$run" >out
              grep -qx 'gateway=gw2.lys-secret.invalid' "$written" || ${fail "a changed gatewayFile overwrote the edited profile"}
              grep -qx 'lys-shell-username=edited' "$written" || ${fail "a changed gatewayFile overwrote the edited username"}
              grep -qF "keeping $PWD/$written" out || ${fail "keeping the edited profile is not said"}
              touch $out
            '';
          # The NixOS and home-manager units are the packaged ones: every
          # line of a resource unit is in the NixOS unit file and in the
          # home-manager unit, with the package's own binary.
          lys-shell-user-units =
            let
              shell = {
                systemd.enable = true;
                portal.enable = true;
              };
              nixos = (nixosWith shell).systemd.user.units;
              home = (homeWith shell).systemd.user.services;
              resources = {
                lys-shell = ../resources/lys-shell.service;
                xdg-desktop-portal-lys-shell = ../resources/xdg-desktop-portal-lys-shell.service;
              };
              packaged = lib.mapAttrs (
                _: lib.mapAttrsRecursive (
                  _: value:
                  lib.replaceStrings [ "/usr/bin/lys-shell" ] [ (lib.getExe pkg) ] (
                    lib.concatStringsSep " " (lib.toList value)
                  )
                )
              ) (lib.mapAttrs (_: import ./unit-file.nix lib) resources);
              homeMisses = lib.concatLists (
                lib.mapAttrsToList (
                  name: sections:
                  lib.concatLists (
                    lib.mapAttrsToList (
                      section: keys:
                      lib.mapAttrsToList (key: _: "${name} ${section}.${key}") (
                        lib.filterAttrs (
                          key: value:
                          lib.concatStringsSep " " (lib.toList (home.${name}.${section}.${key} or [ ])) != value
                        ) keys
                      )
                    ) sections
                  )
                ) packaged
              );
            in
            pkgs.runCommand "lys-shell-user-units" { } ''
              ${lib.optionalString (homeMisses != [ ]) "echo 'the home-manager units differ from the packaged ones in ${toString homeMisses}' >&2; exit 1"}
              ${lib.concatStrings (
                lib.mapAttrsToList (name: resource: ''
                  unit=${nixos."${name}.service".unit}/${name}.service
                  sed 's|/usr/bin/lys-shell|${lib.getExe pkg}|' ${resource} | grep -E '^[A-Za-z]+=' | while IFS= read -r line; do
                    grep -qxF "$line" "$unit" || { echo "the NixOS $unit misses $line" >&2; exit 1; }
                  done
                '') resources
              )}
              if grep -q 'xdg-desktop-portal\.service' ${nixos."lys-shell.service".unit}/lys-shell.service; then
                echo "lys-shell.service waits for the portal frontend, which waits for lys-shell" >&2; exit 1
              fi
              touch $out
            '';
          # The home-manager unit binds to the Wayland session's target,
          # lys-wm-session.target where lys-wm sets it, unless told otherwise.
          lys-shell-session-target =
            let
              unit = modules: (homeWithModules modules).systemd.user.services.lys-shell;
              inSession = unit [ { wayland.systemd.target = "lys-wm-session.target"; } ];
              chosen = unit [
                { wayland.systemd.target = "lys-wm-session.target"; }
                { programs.lys-shell.systemd.target = "chosen.target"; }
              ];
              bound = target: u: u.Install.WantedBy == [ target ] && lib.elem target (lib.toList u.Unit.PartOf);
            in
            pkgs.runCommand "lys-shell-session-target" { } ''
              ${lib.optionalString (!bound "lys-wm-session.target" inSession) "echo 'the unit does not bind to the Wayland session target' >&2; exit 1"}
              ${lib.optionalString (!bound "chosen.target" chosen) "echo 'the unit does not bind to the target set for it' >&2; exit 1"}
              touch $out
            '';
          lys-shell-session-component =
            let
              want = {
                Slice = "session.slice";
                MemoryLow = "256M";
                ManagedOOMPreference = "avoid";
                OOMScoreAdjust = "100";
              };
              shell = {
                systemd.enable = true;
                portal.enable = true;
              };
              nixos = (nixosWith shell).systemd.user.services;
              home = (homeWith shell).systemd.user.services;
              units = {
                "NixOS lys-shell" = nixos.lys-shell.serviceConfig;
                "NixOS portal" = nixos.xdg-desktop-portal-lys-shell.serviceConfig;
                "home-manager lys-shell" = home.lys-shell.Service;
                "home-manager portal" = home.xdg-desktop-portal-lys-shell.Service;
              };
              wrong = lib.filterAttrs (_: config: lib.filterAttrs (key: value: (config.${key} or null) != value) want != { }) units;
            in
            pkgs.runCommand "lys-shell-session-component" { } ''
              ${lib.optionalString (import ./session-component.nix lib != want) "echo 'resources/session-component.conf reads as ${builtins.toJSON (import ./session-component.nix lib)}' >&2; exit 1"}
              ${lib.optionalString (wrong != { }) "echo 'these units miss the session component settings: ${toString (builtins.attrNames wrong)}' >&2; exit 1"}
              for unit in ${./../resources/lys-shell.service} ${./../resources/xdg-desktop-portal-lys-shell.service}; do
                if grep -q '^Slice=' "$unit"; then echo "$unit sets its slice beside the drop-in" >&2; exit 1; fi
              done
              touch $out
            '';
          # A notification sent before the shell is up waits for the shell:
          # the modules hand org.freedesktop.Notifications to the bus, which
          # starts the user service for it, only when there is that service.
          # Installing the package alone claims the name nowhere.
          lys-shell-notifications-activation =
            let
              nixosActivations =
                systemd:
                builtins.filter (p: (p.name or "") == "lys-shell-notifications-activation")
                  (nixosWith { systemd.enable = systemd; }).services.dbus.packages;
              nixosUnit = (nixosWith { systemd.enable = true; }).systemd.user.services.lys-shell;
              homeActivation =
                systemd:
                (homeWith { systemd.enable = systemd; })
                .xdg.dataFile."dbus-1/services/org.freedesktop.Notifications.service".source or null;
              activated = nixosActivations true;
            in
            pkgs.runCommand "lys-shell-notifications-activation" { } ''
              grep -qx 'Name=org.freedesktop.Notifications' ${notificationsActivation}
              grep -qx 'SystemdService=lys-shell.service' ${notificationsActivation}
              grep -qx 'Exec=${pkg}/bin/lys-shell shell' ${notificationsActivation}
              if grep -rlx 'Name=org.freedesktop.Notifications' ${pkg}/share/dbus-1; then
                echo "the package claims org.freedesktop.Notifications wherever it is installed" >&2; exit 1
              fi
              ${lib.optionalString (builtins.length activated != 1) "echo 'NixOS: systemd.enable, and the bus has no activation for the notifications' >&2; exit 1"}
              ${lib.optionalString (nixosActivations false != [ ]) "echo 'NixOS: systemd disabled, and the bus activates a unit that does not exist' >&2; exit 1"}
              ${lib.optionalString (!lib.elem "graphical-session.target" (lib.toList (nixosUnit.unitConfig.Requisite or [ ]))) "echo 'NixOS: an activation outside the session starts the shell with no compositor' >&2; exit 1"}
              ${lib.optionalString (homeActivation true != notificationsActivation) "echo 'home-manager: systemd.enable, and the bus has no activation for the notifications' >&2; exit 1"}
              ${lib.optionalString (homeActivation false != null) "echo 'home-manager: systemd disabled, and the bus activates a unit that does not exist' >&2; exit 1"}
              ${lib.concatMapStrings (p: ''
                cmp ${p}/share/dbus-1/services/org.freedesktop.Notifications.service ${notificationsActivation}
              '') activated}
              touch $out
            '';
          # The package installs the completions its binary generates where
          # bash, zsh and fish look for them, and a binary without a
          # completions command fails the build instead of installing nothing.
          lys-shell-completions =
            let
              installed = {
                bash = "share/bash-completion/completions/lys-shell";
                zsh = "share/zsh/site-functions/_lys-shell";
                fish = "share/fish/vendor_completions.d/lys-shell.fish";
              };
              withoutCompletions = pkgs.testers.testBuildFailure (
                pkgs.runCommand "lys-lock-completions" { nativeBuildInputs = [ pkgs.installShellFiles ]; } ''
                  mkdir -p $out/bin
                  ln -s ${pkg}/bin/lys-lock $out/bin/lys-lock
                  ${lysGo.installCompletions { lys-lock = "completions"; }}
                ''
              );
            in
            pkgs.runCommand "lys-shell-completions" { } ''
              ${lib.concatStrings (
                lib.mapAttrsToList (shell: file: ''
                  [ -s ${pkg}/${file} ] || { echo "the package lacks a non-empty ${file}" >&2; exit 1; }
                  cmp ${pkg}/${file} <(${pkg}/bin/lys-shell completions ${shell}) || { echo "${file} is not what lys-shell completions ${shell} prints" >&2; exit 1; }
                '') installed
              )}
              head -n1 ${pkg}/${installed.zsh} | grep -qx '#compdef lys-shell' || { echo "${installed.zsh} declares no #compdef lys-shell" >&2; exit 1; }
              if find ${pkg}/share/bash-completion ${pkg}/share/zsh ${pkg}/share/fish -name '*lys-lock*' | grep .; then
                echo "the package installs completions for lys-lock, which has no completions command" >&2; exit 1
              fi
              grep -q "unexpected argument 'completions'" ${withoutCompletions}/testBuildFailure.log || { echo "installing the completions of lys-lock failed for another reason:" >&2; cat ${withoutCompletions}/testBuildFailure.log >&2; exit 1; }
              touch $out
            '';
          # Setting an option the shell's modules no longer have says which
          # module of this flake has it now.
          lys-shell-removed-options =
            let
              failed = config: map (a: a.message) (builtins.filter (a: !a.assertion) config.assertions);
              cases = {
                "NixOS secrets.enable" = {
                  config = nixosWith { secrets.enable = true; };
                  want = "Use services.lys-secrets.enable of github:stubbedev/lys's nixosModules.lys-secrets, which nixosModules.lys imports and `programs.lys.enable = true;` turns on.";
                };
                "NixOS greeter" = {
                  config = nixosWith { greeter.enable = true; };
                  want = "Use programs.lys-login.greeter of github:stubbedev/lys's nixosModules.lys-login, which nixosModules.lys imports and `programs.lys.enable = true;` turns on.";
                };
                "NixOS lock" = {
                  config = nixosWith { lock.enable = true; };
                  want = "Use programs.lys-login.lock of github:stubbedev/lys's nixosModules.lys-login, which nixosModules.lys imports and `programs.lys.enable = true;` turns on.";
                };
                "home-manager secrets.enable" = {
                  config = homeWith { secrets.enable = true; };
                  want = "Use services.lys-secrets.enable of github:stubbedev/lys's homeModules.lys-secrets: import it beside homeModules.lys-shell.";
                };
                "home-manager greeter" = {
                  config = homeWith { greeter.enable = true; };
                  want = "Use programs.lys-login.greeter of github:stubbedev/lys's homeModules.lys-login: import it beside homeModules.lys-shell.";
                };
                "home-manager lock" = {
                  config = homeWith { lock.enable = true; };
                  want = "Use programs.lys-login.lock of github:stubbedev/lys's homeModules.lys-login: import it beside homeModules.lys-shell.";
                };
              };
              wrong = lib.filterAttrs (
                _: c:
                let
                  messages = failed c.config;
                in
                !lib.any (lib.hasInfix c.want) messages || lib.any (lib.hasInfix "github:stubbedev/lys-") messages
              ) cases;
              clean = !lib.any (lib.hasInfix "programs.lys-shell") (failed (nixosWith { }) ++ failed (homeWith { }));
            in
            pkgs.runCommand "lys-shell-removed-options" { } ''
              ${lib.concatStrings (
                lib.mapAttrsToList (
                  name: c: "echo ${lib.escapeShellArg "${name} says ${builtins.toJSON (failed c.config)}, want ${c.want}"} >&2\n"
                ) wrong
              )}
              ${lib.optionalString (wrong != { }) "exit 1"}
              ${lib.optionalString (!clean) "echo 'the modules name a removed option no one set' >&2; exit 1"}
              touch $out
            '';
          lys-shell-wrapper-vulkan = pkgs.runCommand "lys-shell-wrapper-vulkan" { } ''
            for bin in ${lib.concatMapStringsSep " " (b: "${pkg}/bin/${b}") pkg.wrapped}; do
              grep -q "${lib.getLib pkgs.vulkan-loader}/lib" "$bin" || { echo "$bin lacks the Vulkan loader on its library path" >&2; exit 1; }
            done
            touch $out
          '';
        };
    };
}
