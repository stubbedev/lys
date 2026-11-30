{self, ...}: {
  perSystem = {
    pkgs,
    self',
    ...
  }: {
    devShells.polkit = pkgs.mkShell {
      inputsFrom = [self'.packages.lys-polkit];

      shellHook = self.lib.cgoShellHook pkgs;

      packages = with pkgs; [
        gopls
        golangci-lint
        delve
        just
        git
        gh
        dbus
      ];

      env = {
        CGO_ENABLED = 0;
        GOTOOLCHAIN = "local";
      };
    };

  };
}
