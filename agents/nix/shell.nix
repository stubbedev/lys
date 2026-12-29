{self, ...}: {
  perSystem = {
    pkgs,
    self',
    ...
  }: {
    devShells.agents = pkgs.mkShell {
      inputsFrom = [self'.packages.lys-agents];

      shellHook = self.lib.cgoShellHook pkgs;

      packages = with pkgs; [
        gopls
        diffutils
        fd
        file
        gawk
        ripgrep
        tree
        util-linux
        golangci-lint
        delve
        just
        git
        gh
      ];

      env = {
        CGO_ENABLED = 0;
        GOTOOLCHAIN = "local";
        LYS_DIST_GO = "${self'.packages.dist-go}/bin/go";
      };
    };
  };
}
