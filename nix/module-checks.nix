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
  in {
    checks.lys-modules-twice = pkgs.runCommand "lys-modules-twice" {} ''
      ${declaredOnce "NixOS" (nixos (twice (lib.attrValues self.nixosModules)))}
      ${declaredOnce "home-manager" (home (twice (lib.attrValues self.homeModules)))}
      touch $out
    '';
  };
}
