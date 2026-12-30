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
    nixos = modules:
      inputs.nixpkgs.lib.nixosSystem {
        modules =
          [
            {
              nixpkgs.hostPlatform = pkgs.stdenv.hostPlatform.system;
              system.stateVersion = lib.trivial.release;
              boot.isContainer = true;
            }
          ]
          ++ modules;
      };
    home = modules:
      inputs.home-manager.lib.homeManagerConfiguration {
        inherit pkgs;
        modules =
          [
            {
              home = {
                username = "alice";
                homeDirectory = "/home/alice";
                stateVersion = lib.trivial.release;
              };
            }
          ]
          ++ modules;
      };
    lysOptions = options:
      lib.concatMap (namespace:
        lib.collect lib.isOption (lib.filterAttrs (name: _: lib.hasPrefix "lys" name) (options.${namespace} or {})))
      ["programs" "services" "boot"];
    declaredOnce = what: eval: let
      options = lysOptions eval.options;
      twice = builtins.filter (option: builtins.length option.declarations != 1) options;
    in
      lib.optionalString (options == []) "echo '${what}: no lys option is declared' >&2; exit 1\n"
      + lib.concatMapStrings (option: "echo '${what}: ${lib.showOption option.loc} is declared ${toString (builtins.length option.declarations)} times' >&2; exit 1\n") twice;
    twice = modules: modules ++ modules;
    every = lib.attrValues self.nixosModules;
    stateful = displayManager:
      (nixos (every
        ++ [
          {
            networking.networkmanager.enable = true;
            programs.lys-shell.enable = true;
            programs.lys-login.greeter = {
              enable = true;
              inherit displayManager;
            };
            services.lys-power.enable = true;
          }
        ])).config;
    persisted = config: map (entry: entry.directory) config.programs.lys.persistence;
    greeterRuntime = let
      declared = map (builtins.match ''const GreeterRuntimePath = "([^"]+)"'') (lib.splitString "\n" (builtins.readFile ../desktop/config/login.go));
      found = lib.findFirst (m: m != null) null declared;
    in
      if found == null
      then throw "desktop/config/login.go declares no GreeterRuntimePath"
      else lib.head found;
    entry = config: directory: lib.findFirst (entry: entry.directory == directory) null config.programs.lys.persistence;
    # The directory the greeter records the frame it hands to the session in,
    # as the Go side names it, so the module and the code cannot drift.
    greeterFrame = let
      declared = map (builtins.match ''const GreeterFramePath = "([^"]+)"'') (lib.splitString "\n" (builtins.readFile ../desktop/splashframe/greeterframe.go));
      found = lib.findFirst (m: m != null) null declared;
    in
      if found == null
      then throw "desktop/splashframe/greeterframe.go declares no GreeterFramePath"
      else builtins.dirOf (lib.head found);
    expect = what: ok: lib.optionalString (!ok) "echo ${lib.escapeShellArg what} >&2; exit 1\n";
    lysDisplayManager = stateful "lys-login";
    greetd = stateful "greetd";
    nothing = (nixos every).config;
    desktop = extra:
      (inputs.nixpkgs.lib.nixosSystem {
        modules = [
          self.nixosModules.lys
          {
            nixpkgs.hostPlatform = pkgs.stdenv.hostPlatform.system;
            system.stateVersion = lib.trivial.release;
            boot.loader.grub.enable = false;
            fileSystems."/" = {
              device = "/dev/vda";
              fsType = "ext4";
            };
            programs.lys.enable = true;
          }
          extra
        ];
      }).config;
    desktopHome = extra: (home [self.homeModules.lys {programs.lys.enable = true;} extra]).config;
    nixosParts = config: {
      inherit (config.programs.lys-wm) enable;
      shell = config.programs.lys-shell.enable;
      settings = config.programs.lys-settings.enable;
      greeter = config.programs.lys-login.greeter.enable;
      lock = config.programs.lys-login.lock.enable;
      files = config.programs.lys-files.enable;
      power = config.services.lys-power.enable;
      secrets = config.services.lys-secrets.enable;
      accounts = config.services.lys-accounts.enable;
      calendar = config.services.lys-calendar.enable;
      contacts = config.services.lys-contacts.enable;
      notes = config.services.lys-notes.enable;
      agents = config.services.lys-agents.enable;
      mail = config.services.lys-mail.enable;
      splash = config.boot.lys-splash.enable;
      ctl = config.programs.lys-ctl.enable;
    };
    homeParts = config: {
      wm = config.programs.lys-wm.enable;
      shell = config.programs.lys-shell.enable;
      polkit = config.services.lys-polkit.enable;
      ctl = config.programs.lys-ctl.enable;
      accounts = config.services.lys-accounts.enable;
      calendar = config.services.lys-calendar.enable;
      contacts = config.services.lys-contacts.enable;
      notes = config.services.lys-notes.enable;
      agents = config.services.lys-agents.enable;
      mail = config.services.lys-mail.enable;
      files = config.programs.lys-files.enable && config.programs.lys-files.defaultApplication;
      viewer = config.programs.lys-viewer.enable && config.programs.lys-viewer.defaultApplication;
    };
    off = parts: lib.attrNames (lib.filterAttrs (_: on: !on) parts);
    on = parts: lib.attrNames (lib.filterAttrs (_: on: on) parts);
    instantiates = drv: lib.hasSuffix ".drv" (builtins.unsafeDiscardStringContext drv.drvPath);
    failed = config: map (a: a.message) (builtins.filter (a: !a.assertion) config.assertions);
    whole = desktop {};
    wholeHome = desktopHome {};
    withoutSplash = desktop {boot.lys-splash.enable = false;};
    mcpRules =
      (home [
        self.homeModules.lys-mcp
        self.homeModules.lys-shell
        {
          programs = {
            lys-mcp.enable = true;
            lys-shell = {
              enable = true;
              settings.mcp.deny-tools = ["tray_list"];
            };
          };
        }
      ]).config;
    asRofi = {
      programs.lys-ctl = {
        enable = true;
        package = pkgs.writeShellScriptBin "lysctl" "";
        rofi = true;
      };
    };
    rofis = {
      NixOS = (nixos [self.nixosModules.lys-ctl asRofi {environment.systemPackages = [pkgs.rofi];}]).config.system.path;
      home-manager = (home [self.homeModules.lys-ctl asRofi {home.packages = [pkgs.rofi];}]).config.home.path;
    };
    rofiLinks = lib.filter (package: lib.getName package == "lys-ctl-rofi");
  in {
    checks.lys-modules-twice = pkgs.runCommand "lys-modules-twice" {} ''
      ${declaredOnce "NixOS" (nixos (twice (lib.attrValues self.nixosModules)))}
      ${declaredOnce "home-manager" (home (twice (lib.attrValues self.homeModules)))}
      touch $out
    '';

    checks.lys-modules-rofi = pkgs.runCommand "lys-modules-rofi" {} (
      expect "NixOS: the desktop installs lysctl as rofi unasked" (rofiLinks whole.environment.systemPackages == [])
      + expect "home-manager: the desktop installs lysctl as rofi unasked" (rofiLinks wholeHome.home.packages == [])
      + lib.concatMapAttrsStringSep "" (what: path: ''
        [[ $(readlink -f ${path}/bin/rofi) == $(readlink -f ${path}/bin/lysctl) ]] || {
          echo "${what}: programs.lys-ctl.rofi leaves rofi as $(readlink -f ${path}/bin/rofi)" >&2
          exit 1
        }
      '')
      rofis
      + "touch $out\n"
    );

    checks.lys-modules-persistence = pkgs.runCommand "lys-modules-persistence" {nativeBuildInputs = [pkgs.jq];} (
      expect "with no lys service enabled, persistence lists ${toString (persisted nothing)}" (nothing.programs.lys.persistence == [])
      + expect "the lys-login greeter's state is not persisted as lys-greeter's, 0700" (entry lysDisplayManager "/var/lib/lys-greeter"
        == {
          directory = "/var/lib/lys-greeter";
          user = "lys-greeter";
          group = "lys-greeter";
          mode = "0700";
        })
      + expect "the greetd greeter's state is not persisted as greeter's, 0700" (entry greetd "/var/lib/lys-greeter"
        == {
          directory = "/var/lib/lys-greeter";
          user = "greeter";
          group = "greeter";
          mode = "0700";
        })
      + expect "lys-login's cursor records and the login screen's changes are not persisted as root's, 0755" (entry lysDisplayManager "/var/lib/lys-login"
        == {
          directory = "/var/lib/lys-login";
          user = "root";
          group = "root";
          mode = "0755";
        })
      + expect "the login screen's changes, at ${greeterRuntime}, lie in no directory programs.lys.persistence lists" (lib.any (dir: lib.hasPrefix (dir + "/") greeterRuntime) (persisted lysDisplayManager))
      + expect "the login screen's changes, at ${greeterRuntime}, lie in no directory greetd persists" (lib.any (dir: lib.hasPrefix (dir + "/") greeterRuntime) (persisted greetd))
      + expect "the login screen's changes greetd persists are not root's, 0755, which is who applies them" (entry greetd "/var/lib/lys-login/greeter"
        == {
          directory = "/var/lib/lys-login/greeter";
          user = "root";
          group = "root";
          mode = "0755";
        })
      + expect "lys-shell's VPN profile record is not persisted 0700" ((entry lysDisplayManager "/var/lib/lys-shell/vpn-profiles").mode or null == "0700")
      + expect "greetd makes no ${greeterFrame} for the greeter to record the frame it hands a session in, owned by greeter 0755 so the session's user reads it" (lib.any (rule: rule == "d ${greeterFrame} 0755 greeter greeter -") greetd.systemd.tmpfiles.rules)
      + ''
        persisted=${pkgs.writeText "persistence.json" (builtins.toJSON lysDisplayManager.programs.lys.persistence)}
        units=${lysDisplayManager.environment.etc."systemd/system".source}
        checked=0
        for unit in "$units"/lys*.service; do
          for dir in $(cat "$unit" "$unit".d/*.conf 2>/dev/null | sed -n 's/^StateDirectory=//p'); do
            checked=$((checked + 1))
            jq -e --arg dir "/var/lib/$dir" 'any(.[].directory; . == $dir or ($dir | startswith(. + "/")))' "$persisted" > /dev/null || {
              echo "$(basename "$unit") keeps state in /var/lib/$dir, which programs.lys.persistence does not list" >&2
              exit 1
            }
          done
        done
        (( checked >= 3 )) || { echo "only $checked StateDirectory= lines in the lys units; the check reads the wrong place" >&2; exit 1; }
        touch $out
      ''
    );

    checks.lys-modules-desktop = pkgs.runCommand "lys-modules-desktop" {} (
      expect "NixOS: the desktop leaves off ${toString (off (nixosParts whole))}" (off (nixosParts whole) == [])
      + expect "NixOS: the desktop fails its assertions: ${toString (failed whole)}" (failed whole == [])
      + expect "NixOS: the greeter is not shown in the session's lys-wm" (whole.programs.lys-login.greeter.compositorPackage == whole.programs.lys-wm.package)
      + expect "NixOS: the desktop has no accounts service" (whole.systemd.services ? lys-users)
      + expect "NixOS: turning the splash off turned off ${toString (lib.remove "splash" (off (nixosParts withoutSplash)))}" (off (nixosParts withoutSplash) == ["splash"])
      + expect "NixOS: without the desktop, ${toString (on (nixosParts (desktop {programs.lys.enable = lib.mkForce false;})))} is on" (on (nixosParts (desktop {programs.lys.enable = lib.mkForce false;})) == [])
      + expect "home-manager: the desktop leaves off ${toString (off (homeParts wholeHome))}" (off (homeParts wholeHome) == [])
      + expect "home-manager: the desktop fails its assertions: ${toString (failed wholeHome)}" (failed wholeHome == [])
      + expect "home-manager: lys-shell does not bind to the lys-wm session" (wholeHome.programs.lys-shell.systemd.target == "lys-wm-session.target")
      + expect "home-manager: without the desktop, ${toString (on (homeParts (desktopHome {programs.lys.enable = lib.mkForce false;})))} is on" (on (homeParts (desktopHome {programs.lys.enable = lib.mkForce false;})) == [])
      + expect "NixOS: the desktop's system does not evaluate" (instantiates whole.system.build.toplevel)
      + expect "home-manager: the desktop's activation does not evaluate" (instantiates wholeHome.home.activationPackage)
      + ''
        tools=$(XDG_CONFIG_HOME=${pkgs.linkFarm "mcp-rules" {"lys-shell/config.yaml" = mcpRules.xdg.configFile."lys-shell/config.yaml".source;}} ${mcpRules.programs.lys-mcp.package}/bin/lys-mcp \
          2>mcp.log <<< '{"jsonrpc":"2.0","id":1,"method":"tools/list"}')
        [[ $tools == *'"tray_menu"'* && $tools != *'"tray_list"'* ]] && ! grep 'mcp policy' mcp.log || {
          cat mcp.log >&2
          echo "home-manager: lys-mcp does not follow programs.lys-shell.settings.mcp" >&2
          exit 1
        }
      ''
      + "touch $out\n"
    );
  };
}
