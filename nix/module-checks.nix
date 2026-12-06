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
    entry = config: directory: lib.findFirst (entry: entry.directory == directory) null config.programs.lys.persistence;
    expect = what: ok: lib.optionalString (!ok) "echo ${lib.escapeShellArg what} >&2; exit 1\n";
    lysDisplayManager = stateful "lys-login";
    greetd = stateful "greetd";
    nothing = (nixos every).config;
  in {
    checks.lys-modules-twice = pkgs.runCommand "lys-modules-twice" {} ''
      ${declaredOnce "NixOS" (nixos (twice (lib.attrValues self.nixosModules)))}
      ${declaredOnce "home-manager" (home (twice (lib.attrValues self.homeModules)))}
      touch $out
    '';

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
      + expect "lys-login's cursor records are not persisted" (lib.elem "/var/lib/lys-login" (persisted lysDisplayManager))
      + expect "lys-login's cursor records are persisted under greetd, which never writes them" (!lib.elem "/var/lib/lys-login" (persisted greetd))
      + expect "lys-shell's VPN profile record is not persisted 0700" ((entry lysDisplayManager "/var/lib/lys-shell/vpn-profiles").mode or null == "0700")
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
  };
}
