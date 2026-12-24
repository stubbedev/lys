def value: "just_value";

def text: map(if type == "string" then . else value end) | join("");

def interpreter:
  ltrimstr("#!") | split(" ") | map(select(. != "")) |
  if .[0] | endswith("/env") then .[1] else .[0] | split("/") | last end;

def shell: . == "sh" or . == "bash";

def exported($settings): .export or $settings.export;

def prelude($settings; $assignments):
  [$assignments[] | select(exported($settings)) | "export \(.name)=\(value)"]
  + [.parameters[] | select(exported($settings)) | "export \(.name)=\(value)"]
  + if ($settings.positional_arguments or (.attributes | index("positional-arguments"))) and (.parameters | length) > 0
    then ["set -- " + ([.parameters[] | value] | join(" "))]
    else []
    end;

def script($settings; $assignments):
  .name as $name
  | (.body | map(text)) as $lines
  | ([.attributes[] | objects | select(has("script"))] | first) as $attribute
  | if $attribute then
      ($attribute.script.command // "sh") as $interpreter
      | select($interpreter | shell)
      | ["#!/usr/bin/env \($interpreter)"] + prelude($settings; $assignments) + $lines
    else
      ($lines[0] | interpreter) as $interpreter
      | select($interpreter | shell)
      | $lines[:1] + prelude($settings; $assignments) + $lines[1:]
    end
  | {path: "\($name).sh", script: join("\n")};

def commands:
  reduce (.body | map(text))[] as $line ({commands: [], open: false};
    if .open then .commands[-1] += "\n" + $line else .commands += [$line] end
    | .open = ($line | endswith("\\")))
  | .commands
  | map(sub("^[@-]+"; ""));

def linewise($settings; $assignments):
  ($settings.shell.command // "sh") as $interpreter
  | select($interpreter | shell)
  | . as $recipe
  | (["#!/usr/bin/env \($interpreter)"] + prelude($settings; $assignments)) as $head
  | reduce commands[] as $command ({files: [], comments: []};
      if $command | startswith("#") then .comments += [$command]
      else .files += [$head + .comments + [$command]] | .comments = []
      end)
  | .files
  | to_entries[]
  | {path: "\($recipe.name)/\(.key + 1).sh", script: (.value | join("\n"))};

.settings as $settings
| [.assignments[]] as $assignments
| .recipes[]
| if .shebang then script($settings; $assignments) else linewise($settings; $assignments) end
| "\($file)/\(.path)", .script
