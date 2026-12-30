{
  lib,
  pkgs,
}: let
  inherit (lib) types;

  json = pkgs.formats.json {};

  optional = type: description:
    lib.mkOption {
      type = types.nullOr type;
      default = null;
      inherit description;
    };

  command = types.nonEmptyListOf types.str;

  hook = types.submodule {
    options = {
      name = optional types.str "What the hook is called, the name of its program when null.";
      matcher = optional types.str "A regular expression for the whole name of the tool, or of the kind of agent for `SubagentStop`. Null is for each.";
      command = lib.mkOption {
        type = command;
        description = "The program and its arguments, no line for a shell. The program is found on the path or named from the root of the file system.";
      };
      timeout = optional (types.ints.between 1 600) "How many seconds it may take, 30 when null.";
    };
  };

  oauth = types.submodule {
    options = {
      clientId = optional types.str "The program that you registered with whoever signs in.";
      clientSecret = optional types.str "Its secret, as `\${NAME}`: what stands here is readable by everybody on the machine.";
      issuer = optional types.str "Who it is registered with.";
      callbackPort = optional types.port "The port on this machine that it was registered with.";
    };
  };

  mcpServer = types.submodule {
    options = {
      type = optional (types.enum ["stdio" "http" "sse"]) "How the server is spoken with. Null is `http` with a `url` and else `stdio`.";
      command = optional types.str "The program of a server that is started.";
      args = optional (types.listOf types.str) "Its arguments.";
      env = optional (types.attrsOf types.str) "Variables it gets beside the common ones. `\${NAME}` is one of the environment.";
      url = optional types.str "The address of a server on the web.";
      headers = optional (types.attrsOf types.str) "Headers it is sent. Write a secret as `\${NAME}`: what stands here is readable by everybody on the machine.";
      oauth = optional oauth "For a server where programs cannot register themselves.";
      timeout = optional types.ints.positive "How many seconds it may take to begin, 30 when null.";
      disabled = optional types.bool "Whether it is left out.";
      enabledTools = optional (types.listOf types.str) "The only tools of it that are offered.";
      disabledTools = optional (types.listOf types.str) "Tools of it that are not offered.";
    };
  };

  languageServer = types.submodule {
    options = {
      command = optional command "The program and its arguments. Null keeps those of a server that lys knows.";
      languages = optional (types.attrsOf types.str) "The id of the language, by the ending or the whole name of a file.";
      roots = optional (types.listOf types.str) "Files at the top of a project of it.";
      options = optional json.type "What it is sent as it starts, its `initializationOptions`.";
      settings = optional json.type "Its settings by their sections.";
    };
  };

  given = value:
    if lib.isAttrs value
    then lib.mapAttrs (_: given) (lib.filterAttrs (_: v: v != null) value)
    else if lib.isList value
    then map given value
    else value;

  file = key: value: lib.mkIf (value != {}) {source = json.generate "lys-agents-${key}.json" {${key} = value;};};
in {
  options = {
    hooks = lib.genAttrs (lib.importJSON ./hook-events.json) (event:
      lib.mkOption {
        type = types.listOf hook;
        default = [];
        description = "Programs that run at ${event} and may refuse it. Written to `lys-agents/hooks.json`.";
      });

    mcpServers = lib.mkOption {
      type = types.attrsOf mcpServer;
      default = {};
      example = lib.literalExpression ''{ wiki = { url = "https://wiki.example/mcp"; headers.Authorization = "Bearer ''${WIKI_TOKEN}"; }; }'';
      description = "Servers of MCP whose tools the agents have. Written to `lys-agents/mcp.json`.";
    };

    languageServers = lib.mkOption {
      type = types.attrsOf languageServer;
      default = {};
      example = lib.literalExpression ''{ typescript-language-server.command = [(lib.getExe pkgs.typescript) "--lsp" "--stdio"]; }'';
      description = "Language servers beside those that lys knows, or in place of the one of the same name. Written to `lys-agents/lsp.json`.";
    };
  };

  files = cfg: {
    "lys-agents/hooks.json" = file "hooks" (lib.mapAttrs (_: map given) (lib.filterAttrs (_: all: all != []) cfg.hooks));
    "lys-agents/mcp.json" = file "mcpServers" (given cfg.mcpServers);
    "lys-agents/lsp.json" = file "servers" (lib.mapAttrs (_: lib.filterAttrs (_: v: v != null)) cfg.languageServers);
  };
}
