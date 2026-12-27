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
      licenses = {
        spdx = ../packaging/licenses.spdx;
        copyright = ../packaging/debian/copyright;
      };

      meta = {
        description = "the lys desktop's MCP server over stdio";
        homepage = "https://github.com/stubbedev/lys/tree/main/mcp";
        mainProgram = "lys-mcp";
        platforms = lib.platforms.unix;
      };
    };
  };
}
