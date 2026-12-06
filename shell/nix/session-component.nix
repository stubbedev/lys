lib:
let
  settings = lib.filter (line: lib.hasInfix "=" line) (
    lib.splitString "\n" (builtins.readFile ../resources/session-component.conf)
  );
  pair =
    line:
    let
      parts = lib.splitString "=" line;
    in
    lib.nameValuePair (lib.head parts) (lib.concatStringsSep "=" (lib.tail parts));
in
lib.listToAttrs (map pair settings)
