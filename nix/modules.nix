{self, ...}: let
  enable = lib:
    lib.mkEnableOption ''
      the lys desktop: every lys app and service, each with the defaults its own
      module gives it. Each is set with `mkDefault`, so an app's own option still
      turns it off'';
in {
  flake.nixosModules = import ./keyed.nix "nixosModules" {
    lys = {
      config,
      lib,
      ...
    }: {
      imports = with self.nixosModules; [
        lys-wm
        lys-shell
        lys-login
        lys-settings
        lys-files
        lys-power
        lys-secrets
        lys-accounts
        lys-calendar
        lys-contacts
        lys-notes
        lys-agents
        lys-mail
        lys-splash
        lys-ctl
      ];

      options.programs.lys.enable = enable lib;

      config = lib.mkIf config.programs.lys.enable {
        programs.lys-wm.enable = lib.mkDefault true;
        programs.lys-shell.enable = lib.mkDefault true;
        programs.lys-login = {
          greeter = {
            enable = lib.mkDefault true;
            compositorPackage = lib.mkDefault config.programs.lys-wm.package;
          };
          lock.enable = lib.mkDefault true;
        };
        programs.lys-files.enable = lib.mkDefault true;
        services.lys-power.enable = lib.mkDefault true;
        services.lys-secrets.enable = lib.mkDefault true;
        services.lys-accounts.enable = lib.mkDefault true;
        services.lys-calendar.enable = lib.mkDefault true;
        services.lys-contacts.enable = lib.mkDefault true;
        services.lys-notes.enable = lib.mkDefault true;
        services.lys-agents.enable = lib.mkDefault true;
        services.lys-mail.enable = lib.mkDefault true;
        boot.lys-splash.enable = lib.mkDefault true;
        programs.lys-ctl.enable = lib.mkDefault true;
      };
    };
  };

  flake.homeModules = import ./keyed.nix "homeModules" {
    lys = {
      config,
      lib,
      ...
    }: {
      imports = with self.homeModules; [
        lys-wm
        lys-shell
        lys-polkit
        lys-files
        lys-viewer
        lys-accounts
        lys-calendar
        lys-contacts
        lys-notes
        lys-agents
        lys-mail
        lys-ctl
      ];

      options.programs.lys.enable = enable lib;

      config = lib.mkIf config.programs.lys.enable {
        programs.lys-wm.enable = lib.mkDefault true;
        programs.lys-shell.enable = lib.mkDefault true;
        services.lys-polkit.enable = lib.mkDefault true;
        services.lys-accounts.enable = lib.mkDefault true;
        services.lys-calendar.enable = lib.mkDefault true;
        services.lys-contacts.enable = lib.mkDefault true;
        services.lys-notes.enable = lib.mkDefault true;
        services.lys-agents.enable = lib.mkDefault true;
        services.lys-mail.enable = lib.mkDefault true;
        programs.lys-ctl.enable = lib.mkDefault true;
        programs.lys-files = {
          enable = lib.mkDefault true;
          defaultApplication = lib.mkDefault true;
        };
        programs.lys-viewer = {
          enable = lib.mkDefault true;
          defaultApplication = lib.mkDefault true;
        };
      };
    };
  };
}
