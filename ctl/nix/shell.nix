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
    devShells.ctl = pkgs.mkShell {
      inputsFrom = [self'.packages.lys-ctl];

      shellHook = self.lib.cgoShellHook pkgs;

      packages = with pkgs; [
        gopls
        dbus
        golangci-lint
        just
        strace
        "${inputs.lys-ci}"
      ];
      env = {
        CGO_ENABLED = 0;
        GOTOOLCHAIN = "local";
        LYS_DIST_GO = "${self'.packages.dist-go}/bin/go";
      };
    };
  };
}
