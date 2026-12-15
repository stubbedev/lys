lib: source: names: let
  lines = lib.splitString "\n" (builtins.readFile source);
  declared = name: let
    found = lib.findFirst (m: m != null) null (map (builtins.match ''const ${name} = "([^"]+)"'') lines);
  in
    if found == null
    then throw "${toString source} declares no ${name}"
    else lib.head found;
  phrases = lib.genAttrs names declared;
  pythonName = name:
    lib.toUpper (lib.concatStrings (lib.imap0 (i: c:
      if i > 0 && c != lib.toLower c
      then "_${c}"
      else c) (lib.stringToCharacters name)));
in
  phrases
  // {
    python = lib.concatMapStrings (name: "${pythonName name} = ${builtins.toJSON phrases.${name}}\n") names;
  }
