{
  pkgs,
  self,
}: let
  version = "0.5.6";
  mail = pkgs.stdenvNoCC.mkDerivation {
    pname = "lys-mail";
    inherit version;
    src = pkgs.fetchurl {
      url = "https://github.com/stubbedev/lys/releases/download/v${version}/lys-mail-${version}-x86_64-linux.tar.gz";
      hash = "sha256-W++Ej53YKWkKfExQC/CzciRo1mzA+gT/Mh4jIFTZuEY=";
    };
    dontBuild = true;
    installPhase = ''
      install -Dm755 -t "$out/bin" lys-mail lys-mail-body
      substituteInPlace lys-mail.service dev.stubbe.lys.Mail1.service --replace-fail /usr/bin "$out/bin"
      install -Dm644 -t "$out/lib/systemd/user" lys-mail.service
      install -Dm644 -t "$out/share/dbus-1/services" dev.stubbe.lys.Mail1.service
    '';
  };
  event = uid: title: ''
    BEGIN:VCALENDAR
    VERSION:2.0
    PRODID:-//made up//
    BEGIN:VEVENT
    UID:${uid}
    DTSTAMP:20260101T000000Z
    DTSTART:20990302T090000Z
    DURATION:PT1H
    SUMMARY:${title}
    END:VEVENT
    END:VCALENDAR
  '';
  card = uid: name: ''
    BEGIN:VCARD
    VERSION:3.0
    UID:${uid}
    FN:${name}
    N:${name};;;;
    END:VCARD
  '';
in {
  name = "update-from-${version}";
  outputs = ["Virtual-1" "Virtual-2"];
  backgroundOnly = false;

  machineConfig = {
    lib,
    options,
    ...
  }: {
    config = lib.mkMerge [
      {environment.systemPackages = [pkgs.sqlite];}
      (lib.mkIf (!(options.services ? lys-mail)) {
        environment.systemPackages = [mail];
        services.dbus.packages = [mail];
        systemd.packages = [mail];
        systemd.user.services.lys-mail.wantedBy = ["graphical-session.target"];
      })
    ];
  };

  next = {
    imports = with self.nixosModules; [lys-mail lys-calendar lys-contacts lys-notes];
    services = {
      lys-mail.enable = true;
      lys-calendar.enable = true;
      lys-contacts.enable = true;
      lys-notes.enable = true;
    };
    # NixOS restarts Mail in the switch. The packages of Debian and Fedora leave
    # the former one running until the next login, which is the harder case.
    systemd.user.services.lys-mail.restartIfChanged = false;
  };

  home = {
    ".config/lys-shell/config.yaml" = ''
      modules:
        clock:
          calendars:
            - {path: ~/calendars/work, color: blue}
            - {path: ~/calendars/home}
      launcher:
        search:
          contacts:
            folder: ~/contacts
    '';
    "calendars/work/planning.ics" = event "planning" "Planning";
    "calendars/home/dentist.ics" = event "dentist" "Dentist";
    "contacts/nora.vcf" = card "nora" "Nora Lind";
    "contacts/friends/jonas.vcf" = card "jonas" "Jonas Weber";
    ".local/share/lys-shell/notes/20260103-100000.md" = "Leek soup\n";
    ".local/share/lys-shell/reminders.json" = builtins.toJSON {
      version = 1;
      reminders = [
        {
          label = "call the bank";
          started = "2026-01-01T08:00:00Z";
          at = "2099-03-02T17:00:00Z";
        }
        {
          label = "water the plants";
          started = "2026-01-01T08:00:00Z";
          at = "2099-03-02T18:00:00.5+01:00";
        }
      ];
    };
    ".config/lys-mail/accounts.yaml" = ''
      accounts:
        - id: work
          identity: {address: ada@example.org}
          imap: {host: imap.example.org}
          smtp: {host: smtp.example.org}
        - id: private
          identity: {address: ada@private.example}
          imap: {host: imap.private.example}
          smtp: {host: smtp.private.example}
    '';
  };

  params = {
    inherit version;
    mail = "${../mail/store/testdata/0.5.6.db.gz}";
  };
  scripts = [./update-vm.py];
}
