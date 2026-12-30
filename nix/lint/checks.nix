{
  perSystem = {
    config,
    lib,
    pkgs,
    ...
  }: let
    root = ../..;
    tools = builtins.attrNames (builtins.readDir ../../ci/tools/bin);
    tracked = filter:
      lib.fileset.toSource {
        inherit root;
        fileset = lib.fileset.intersection (lib.fileset.gitTracked root) (lib.fileset.fileFilter filter root);
      };
    shellcheckJustfiles = pkgs.writeShellApplication {
      name = "shellcheck-justfiles";
      runtimeInputs = [pkgs.just pkgs.jq pkgs.shellcheck];
      runtimeEnv.JUSTFILE_SCRIPTS = ./justfile-scripts.jq;
      text = builtins.readFile ./shellcheck.sh;
    };
  in {
    checks.shellcheck = pkgs.runCommand "lys-shellcheck" {nativeBuildInputs = [shellcheckJustfiles];} ''
      cd ${./fixtures}
      shellcheck-justfiles clean.just
      for fixture in SC*.just; do
        code=''${fixture%%-*}
        if shellcheck-justfiles "$fixture" > "$TMPDIR/findings"; then
          echo "shellcheck-justfiles passed $fixture, which has $code" >&2
          exit 1
        fi
        grep -q "$code" "$TMPDIR/findings" || { cat "$TMPDIR/findings" >&2; echo "shellcheck-justfiles failed $fixture without $code" >&2; exit 1; }
      done
      cd ${tracked (file: file.name == "justfile" || file.hasExt "sh" || builtins.elem file.name tools)}
      mapfile -d "" -t files < <(find . -type f -printf '%P\0' | sort -z)
      shellcheck-justfiles "''${files[@]}"
      touch $out
    '';
    checks.vm-console = pkgs.runCommand "lys-vm-console" {nativeBuildInputs = [pkgs.python3Minimal];} ''
      cd ${lib.fileset.toSource {
        root = ../vm-test;
        fileset = lib.fileset.fileFilter (file: file.hasExt "py") ../vm-test;
      }}
      python3 -m unittest console_test logind_test
      touch $out
    '';
    checks.nix-format = pkgs.runCommand "lys-nix-format" {nativeBuildInputs = [config.formatter];} ''
      printf '{a=1;}\n' > "$TMPDIR/unformatted.nix"
      if alejandra --check "$TMPDIR/unformatted.nix"; then
        echo "alejandra --check passed a file it would format" >&2
        exit 1
      fi
      alejandra --check ${tracked (file: file.hasExt "nix")}
      touch $out
    '';
  };
}
