{lib, ...}: {
  key = "github:stubbedev/lys#persistence";

  options.programs.lys.persistence = lib.mkOption {
    type = lib.types.listOf (lib.types.submodule {
      options = {
        directory = lib.mkOption {
          type = lib.types.strMatching "/var/lib/.+";
          description = "The directory a lys service keeps state in.";
        };
        user = lib.mkOption {
          type = lib.types.str;
          default = "root";
          description = "The user the service creates it for.";
        };
        group = lib.mkOption {
          type = lib.types.str;
          default = "root";
          description = "The group the service creates it for.";
        };
        mode = lib.mkOption {
          type = lib.types.strMatching "0[0-7]{3}";
          default = "0755";
          description = "The mode the service creates it with.";
        };
      };
    });
    default = [];
    example = lib.literalExpression ''
      {
        environment.persistence."/persist".directories = config.programs.lys.persistence;
      }
    '';
    description = ''
      The directories the enabled lys services keep their state in, with the
      owner and mode each is created with, filled by lys's modules: the
      greeter's last user and session, lys-login's cursor records and the
      login screen's changes lys-settings applies with its background, the
      accounts service's pictures, lys-power's charge history, lys-shell's
      record of the VPN profiles it wrote. A system whose root is erased at
      boot persists them, in the entry shape the impermanence module takes,
      so a reboot neither forgets them nor treats a declared VPN profile as
      edited. Read it; lys's modules set it.
    '';
  };
}
