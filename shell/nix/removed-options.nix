lib: output: where:
let
  removed =
    path: module: option:
    lib.mkRemovedOptionModule ([ "programs" "lys-shell" ] ++ path) ''
      Use ${option} of github:stubbedev/lys's ${output}.${module}${where}.
    '';
in
[
  (removed [ "secrets" "enable" ] "lys-secrets" "services.lys-secrets.enable")
  (removed [ "greeter" ] "lys-login" "programs.lys-login.greeter")
  (removed [ "lock" ] "lys-login" "programs.lys-login.lock")
]
