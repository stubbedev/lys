{self, ...}: {
  perSystem = {
    pkgs,
    self',
    ...
  }: {
    devShells.splash = pkgs.mkShell {
      inputsFrom = [self'.packages.lys-splash];

      shellHook = self.lib.cgoShellHook pkgs;

      packages = with pkgs; [
        gopls
        golangci-lint
        delve
        just
        git
        gh
        "${../../ci/tools}"
      ];

      env = {
        CGO_ENABLED = 0;
        GOTOOLCHAIN = "local";
      };
    };
  };
}
