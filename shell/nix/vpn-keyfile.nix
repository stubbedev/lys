lib: let
  contract = lib.importJSON ../../desktop/service/network/openconnect-keyfile.json;
  variant = {
    "0" = "8";
    "1" = "9";
    "2" = "a";
    "3" = "b";
    "4" = "8";
    "5" = "9";
    "6" = "a";
    "7" = "b";
    "8" = "8";
    "9" = "9";
    "a" = "a";
    "b" = "b";
    "c" = "8";
    "d" = "9";
    "e" = "a";
    "f" = "b";
  };
  escape = lib.replaceStrings ["\\"] ["\\\\"];
  value = plain: file:
    if file == null
    then escape plain
    else "${fromFile}${file}";
  fromFile = "\\@";
in rec {
  inherit (contract) protocols;
  inherit fromFile;

  oneLine = "[^[:space:]]([^\n]*[^[:space:]])?";

  uuid = name: let
    hash = builtins.hashString "sha256" "lys-shell vpn ${name}";
    at = start: length: builtins.substring start length hash;
  in "${at 0 8}-${at 8 4}-8${at 13 3}-${variant.${at 16 1}}${at 17 3}-${at 20 12}";

  fileName = name: "lys-shell-vpn-${name}.nmconnection";

  keyfile = name: profile:
    lib.generators.toINI {} (
      lib.recursiveUpdate contract.keyfile {
        connection = {
          id = escape profile.name;
          uuid = uuid name;
        };
        vpn =
          {
            ${contract.keys.gateway} = value profile.gateway profile.gatewayFile;
            ${contract.keys.protocol} = profile.protocol;
          }
          // lib.optionalAttrs (profile.username != null || profile.usernameFile != null) {
            ${contract.keys.username} = value profile.username profile.usernameFile;
          }
          // lib.optionalAttrs profile.sso {${contract.keys.sso} = contract.ssoOn;};
      }
    );
}
