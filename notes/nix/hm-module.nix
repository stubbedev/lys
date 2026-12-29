self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-notes;
  activation = "dbus-1/services/dev.stubbe.lys.Notes1.service";
in {
  options.services.lys-notes = import ./options.nix self {inherit lib pkgs;};

  config = lib.mkIf cfg.enable {
    xdg.dataFile.${activation}.source = "${cfg.package}/share/${activation}";
    xdg.configFile."systemd/user/lys-notes.service".source = "${cfg.package}/lib/systemd/user/lys-notes.service";
  };
}
