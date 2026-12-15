{
  perSystem = {
    lib,
    lysGo,
    ...
  }: {
    packages.lys-mcp = lysGo.build {
      pname = "lys-mcp";
      subPackages = ["mcp/cmd/lys-mcp"];
      doCheck = false;
      meta = {
        description = "the lys desktop's MCP server over stdio";
        homepage = "https://github.com/stubbedev/lys/tree/main/mcp";
        license = "MIT";
        mainProgram = "lys-mcp";
        platforms = lib.platforms.unix;
      };
    };
  };
}
