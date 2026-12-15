{
  inputs,
  self,
  ...
}: {
  perSystem = {
    pkgs,
    self',
    ...
  }: {
    devShells.mcp = pkgs.mkShell {
      inputsFrom = [self'.packages.lys-mcp];

      shellHook = self.lib.cgoShellHook pkgs;

      packages = with pkgs; [
        gopls
        golangci-lint
        just
        "${inputs.lys-ci}"
      ];
      CGO_ENABLED = "0";
      GOTOOLCHAIN = "local";
    };
  };
}
