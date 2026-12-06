self: {
  config,
  lib,
  pkgs,
  ...
}: let
  cfg = config.services.lys-power;
in {
  imports = [../../nix/persistence.nix];

  options.services.lys-power = {
    enable = lib.mkEnableOption "lys-power, adaptive battery charging and power profile switching";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.lys-power;
      defaultText = lib.literalExpression "lys.packages.\${system}.lys-power";
      description = "The lys-power package, whose system unit, user unit and tmpfiles rule are installed.";
    };

    autoBrightness.enable = lib.mkEnableOption "automatic screen brightness, the lys-power-brightness user service, in every graphical session, and the D-Bus activated camera check for a face before the idle dim";

    devicePower = {
      policy = lib.mkOption {
        type = lib.types.enum ["battery" "always" "off"];
        default = "battery";
        description = ''
          When idle devices power down: `battery` on battery only, with
          everything back at full performance on AC; `always` keeps PCI
          runtime power management and USB autosuspend on AC as well;
          `off` leaves every device alone.
        '';
      };

      deny = lib.mkOption {
        type = lib.types.listOf (lib.types.strMatching "(pci|usb):[0-9a-fA-F]{4}:[0-9a-fA-F]{4}");
        default = [];
        example = ["usb:046d:c52b" "pci:8086:a840"];
        description = "Devices the device power policy never touches, as pci:vendor:device or usb:vendor:product.";
      };
    };

    maskEmbeddedControllerGpe = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = ''
        Mask the ACPI embedded controller's own general purpose event line
        with `acpi_mask_gpe=0x6E`, so a suspend that line aborts after three
        seconds lasts its full length.

        An embedded controller whose GPE fires continuously, and carries
        `CAN_WAKE`, ends s2idle about three seconds in with `pm_wakeup_irq = 9`
        while no wakeup source counts a wake. Masking that GPE is the
        mitigation, and lys-wm then stops re-requesting the sleep the user is
        still idle for.

        It costs the controller's interrupt: its byte transactions fall back
        to the driver's polled path, which is slower per read, which is why
        this is off by default. On the machine this was measured on nothing
        observable is lost, because no controller event ever fired there: no
        `0x84` query was sent and no `_Qxx` method evaluated, so the line only
        ever carried transaction completions.
      '';
    };

    usbWake = lib.mkOption {
      type = lib.types.enum ["keep" "battery"];
      default = "keep";
      description = ''
        Whether removable USB devices may wake the machine: `keep` leaves
        every device's wakeup alone; `battery` disables it on removable USB
        devices on battery, so a mouse bumped in a bag does not wake a
        closed laptop, and enables it again on AC.
      '';
    };
  };

  config = lib.mkMerge [
    (lib.mkIf cfg.enable {
      assertions = [
        {
          assertion = !config.services.power-profiles-daemon.enable;
          message = "services.lys-power sets the power profile itself, and does not start beside power-profiles-daemon: set services.power-profiles-daemon.enable = false.";
        }
        {
          assertion = !(config.services.tuned.enable && config.services.tuned.ppdSupport);
          message = "services.lys-power sets the power profile itself, and does not start beside tuned's power-profiles-daemon API: set services.tuned.ppdSupport = false.";
        }
      ];

      environment.systemPackages = [cfg.package];
      systemd.packages = [cfg.package];
      systemd.tmpfiles.packages = [cfg.package];
      programs.lys.persistence = [{directory = "/var/lib/lys-power";}];
      environment.etc."systemd/system-sleep/lys-power".source = "${cfg.package}/lib/systemd/system-sleep/lys-power";
      services.dbus.packages = [cfg.package];
      services.upower.enable = true;
      security.polkit.enable = lib.mkDefault true;
      systemd.services.lys-power = {
        wantedBy = ["graphical.target"];
        environment = {
          LYS_POWER_DEVICE_POLICY = cfg.devicePower.policy;
          LYS_POWER_DEVICE_DENY = lib.concatStringsSep " " cfg.devicePower.deny;
          LYS_POWER_USB_WAKE = cfg.usbWake;
        };
      };
    })
    (lib.mkIf cfg.maskEmbeddedControllerGpe {
      boot.kernelParams = ["acpi_mask_gpe=0x6E"];
    })
    (lib.mkIf cfg.autoBrightness.enable {
      environment.systemPackages = [cfg.package];
      systemd.packages = [cfg.package];
      services.dbus.packages = [cfg.package];
      systemd.user.services.lys-power-brightness.wantedBy = ["graphical-session.target"];
    })
  ];
}
