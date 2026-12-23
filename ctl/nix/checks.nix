{self, ...}: {
  perSystem = {
    lib,
    lysGo,
    pkgs,
    ...
  }: let
    pkg = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-ctl;
    installed = {
      bash = "share/bash-completion/completions/lysctl";
      zsh = "share/zsh/site-functions/_lysctl";
      fish = "share/fish/vendor_completions.d/lysctl.fish";
    };
    refusal = "this binary prints no completions";
    withoutCompletions = pkgs.testers.testBuildFailure (
      pkgs.runCommand "mute-completions" {nativeBuildInputs = [pkgs.installShellFiles];} ''
        mkdir -p $out/bin
        ln -s ${pkgs.writeShellScript "mute" ''
          echo "${refusal}" >&2
          exit 1
        ''} $out/bin/mute
        ${lysGo.installCompletions {mute = "completion";}}
      ''
    );
  in {
    checks.lys-ctl-completions = pkgs.runCommand "lys-ctl-completions" {} ''
      ${lib.concatStrings (lib.mapAttrsToList (shell: file: ''
          [ -s ${pkg}/${file} ] || { echo "the package lacks a non-empty ${file}" >&2; exit 1; }
          cmp ${pkg}/${file} <(${lib.getExe pkg} completion ${shell}) || { echo "${file} is not what lysctl completion ${shell} prints" >&2; exit 1; }
        '')
        installed)}
      head -n1 ${pkg}/${installed.zsh} | grep -qx '#compdef lysctl' || { echo "${installed.zsh} declares no #compdef lysctl" >&2; exit 1; }
      grep -qxF "${refusal}" ${withoutCompletions}/testBuildFailure.log || { echo "installing the completions of a binary that prints none failed for another reason:" >&2; cat ${withoutCompletions}/testBuildFailure.log >&2; exit 1; }
      touch $out
    '';
  };
}
