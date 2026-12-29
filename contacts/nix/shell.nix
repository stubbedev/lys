{self, ...}: {
  perSystem = {
    pkgs,
    self',
    ...
  }: {
    devShells.contacts = pkgs.mkShell {
      inputsFrom = [self'.packages.lys-contacts];

      shellHook = self.lib.cgoShellHook pkgs;

      packages = with pkgs; [
        gopls
        dbus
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
