# The component a flake output belongs to: of the names in components, the
# longest one the output's name is or starts with, or "" for none.
{
  lib,
  components,
}: name:
lib.foldl' (
  longest: c:
    if (name == c || lib.hasPrefix "${c}-" name) && lib.stringLength c > lib.stringLength longest
    then c
    else longest
) ""
components
