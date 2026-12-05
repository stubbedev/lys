{
  inputs,
  lib,
  pkgs,
  module,
  name,
  package,
}: let
  configure = settings:
    inputs.home-manager.lib.homeManagerConfiguration {
      inherit pkgs;
      modules = [
        module
        {
          home = {
            username = "alice";
            homeDirectory = "/home/alice";
            stateVersion = "25.11";
          };
          programs.${name} = settings;
        }
      ];
    };
  eval = settings: (configure settings).config;
  on = eval {
    enable = true;
    defaultApplication = true;
  };
  off = eval {enable = true;};
  disabled = builtins.tryEval (eval {defaultApplication = true;}).home.packages;
  fail = cond: message: lib.optionalString cond "echo ${lib.escapeShellArg message} >&2; exit 1";
in
  pkgs.runCommand "${name}-hm-module" {nativeBuildInputs = [pkgs.xdg-utils];} ''
    ${fail (!lib.elem package on.home.packages) "${name} is not in home.packages"}
    ${fail (off.xdg.configFile ? "mimeapps.list") "programs.${name} without defaultApplication writes mimeapps.list"}
    ${fail (off.xdg.mimeApps.defaultApplicationPackages != []) "programs.${name} without defaultApplication names default application packages"}
    ${fail disabled.success "programs.${name}.defaultApplication without programs.${name}.enable evaluates"}

    entries=(${package}/share/applications/*.desktop)
    if [ "''${#entries[@]}" -ne 1 ]; then
      echo "${package} installs ''${#entries[@]} desktop entries, want 1" >&2
      exit 1
    fi
    entry=$(basename "''${entries[0]}")
    IFS=';' read -ra types <<< "$(sed -n 's/^MimeType=//p' "''${entries[0]}")"
    if [ "''${#types[@]}" -eq 0 ]; then
      echo "$entry declares no MIME type" >&2
      exit 1
    fi

    export HOME=$TMPDIR XDG_CONFIG_HOME=$TMPDIR/config XDG_DATA_HOME=$TMPDIR/data XDG_DATA_DIRS=${package}/share
    mkdir -p "$XDG_CONFIG_HOME" "$XDG_DATA_HOME"
    cp ${on.xdg.configFile."mimeapps.list".source} "$XDG_CONFIG_HOME/mimeapps.list"
    for type in "''${types[@]}"; do
      answer=$(xdg-mime query default "$type")
      if [ "$answer" != "$entry" ]; then
        echo "xdg-mime query default $type answers '$answer', want $entry" >&2
        exit 1
      fi
    done

    for type in "''${types[@]}"; do printf '%s=%s\n' "$type" "$entry"; done | sort > want
    sed -n '/^\[Default Applications\]$/,/^\[/{/=/p}' "$XDG_CONFIG_HOME/mimeapps.list" | sort > got
    if ! diff -u want got; then
      echo "mimeapps.list's default applications are not exactly the types $entry declares" >&2
      exit 1
    fi
    touch $out
  ''
