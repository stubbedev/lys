lib: let
  source = ../internal/compositor/inherit.go;
  lines = lib.splitString "\n" (builtins.readFile source);
  declared = name: let
    found = lib.findFirst (m: m != null) null (map (builtins.match ''const ${name} = "([^"]+)"'') lines);
  in
    if found == null
    then throw "${toString source} declares no ${name}"
    else lib.head found;
  fades = declared "HandoverFades";
  cuts = declared "HandoverCuts";
in {
  inherit fades cuts;
  python = ''
    HANDOVER_FADES = ${builtins.toJSON fades}
    HANDOVER_CUTS = ${builtins.toJSON cuts}
  '';
}
