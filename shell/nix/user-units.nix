lib:
{ package, target }:
let
  substitute =
    lib.replaceStrings
      [ "/usr/bin/lys-shell" "graphical-session.target" ]
      [
        (lib.getExe package)
        target
      ];
  unit =
    file:
    let
      parsed = lib.mapAttrsRecursive (
        _: value: if lib.isList value then map substitute value else substitute value
      ) (import ./unit-file.nix lib file);
    in
    parsed
    // {
      Service = parsed.Service // import ./session-component.nix lib;
      Install = lib.mapAttrs (_: lib.toList) (parsed.Install or { });
    };
in
{
  lys-shell = unit ../resources/lys-shell.service;
  xdg-desktop-portal-lys-shell = unit ../resources/xdg-desktop-portal-lys-shell.service;
}
