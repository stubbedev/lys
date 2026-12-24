lib: file: let
  step = acc: line: let
    header = builtins.match "\\[(.+)]" line;
    pair = builtins.match "([A-Za-z0-9-]+)=(.*)" line;
  in
    if header != null
    then acc // {section = lib.head header;}
    else if pair == null
    then acc
    else if acc.section == null
    then throw "${toString file}: ${line} comes before any [section]"
    else
      acc
      // {
        entries =
          acc.entries
          ++ [
            {
              inherit (acc) section;
              key = lib.elemAt pair 0;
              value = lib.elemAt pair 1;
            }
          ];
      };
  parsed = lib.foldl' step {
    section = null;
    entries = [];
  } (lib.splitString "\n" (builtins.readFile file));
  values = entries:
    lib.mapAttrs (
      _: group: let
        all = map (entry: entry.value) group;
      in
        if lib.length all == 1
        then lib.head all
        else all
    ) (lib.groupBy (entry: entry.key) entries);
in
  lib.mapAttrs (_: values) (lib.groupBy (entry: entry.section) parsed.entries)
