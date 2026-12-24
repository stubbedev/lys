### Portal Dialogs

portal-unnamed-app = Een toepassing
portal-allow = Toestaan
portal-allow-once = Eenmalig toestaan
portal-allow-chat = Altijd voor deze chat
portal-tool-title = { $tool } toestaan?
portal-permission = Toestemming
portal-deny = Weigeren
portal-cancel = Annuleren

## Authentication
portal-auth-title = Authenticatie vereist
portal-auth-submit = Authenticeren
portal-auth-detail = { $label }: { $value }

## Account information
portal-account-title = Accountgegevens delen?
portal-account-reason = Een toepassing vraagt om je naam en avatar.
portal-account-share = Delen
portal-account-choose-picture = Afbeelding kiezen…
portal-account-remove-picture = Afbeelding wissen

## Passwords
portal-password = Wachtwoord
portal-password-repeat = Herhaal het wachtwoord
portal-password-wrong = Het wachtwoord was onjuist. Probeer het opnieuw.
portal-password-empty = Voer een wachtwoord in.
portal-password-mismatch = De wachtwoorden komen niet overeen.
portal-password-unlock = Ontgrendelen
portal-password-continue = Doorgaan

## Wallpaper
portal-wallpaper-title = Als achtergrond instellen?
portal-wallpaper-set = Achtergrond instellen

## USB devices
portal-usb-title = Toegang tot USB-apparaten toestaan?
portal-usb-body = De app kan de aangevinkte apparaten gebruiken tot je dat intrekt.
portal-usb-read-only = { $device } – alleen lezen
portal-usb-read-write = { $device } – lezen en schrijven

## Launchers
portal-install-title = ‘{ $name }’ installeren?
portal-install-title-unnamed = Starter installeren?
portal-install-target = Opent { $address }
portal-install = Installeren

## Applications
portal-open-title = Openen met
portal-open-target = Kies een toepassing om ‘{ $target }’ te openen.
portal-open-search = Toepassingen zoeken…
portal-open-always = Altijd voor dit bestandstype gebruiken
portal-open = Openen

## Global shortcuts
portal-shortcuts-title = Algemene sneltoetsen
portal-shortcuts-allow = Algemene sneltoetsen toestaan?
portal-shortcuts-in-background = Ze werken terwijl de app op de achtergrond is.
portal-shortcuts-unidentified = Deze app kon niet worden herkend, dus ze gelden alleen tot de app deze sessie sluit.
portal-shortcuts-none = Deze app heeft geen sneltoetsen.
portal-shortcuts-config-keys = De toetsen stel je in bij de sneltoetsen van je compositor.
portal-shortcuts-config-bind = Instellen in je compositor
portal-shortcuts-line = • { $shortcut }: { $keys }
portal-shortcuts-used-here = { $shortcut } gebruikt { $keys } al
portal-shortcuts-used = Een andere sneltoets gebruikt { $keys } al.
portal-shortcuts-refused = { $keys } kan geen algemene sneltoets zijn.
portal-shortcuts-unknown-key = { $keys } is geen toets voor een sneltoets.
portal-shortcuts-save = Opslaan
portal-shortcuts-done = Klaar
portal-shortcuts-close = Sluiten

## Remote control and input capture
portal-device-keyboard = je toetsenbord
portal-device-pointer = je aanwijzer
portal-device-touchscreen = je touchscreen
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } en { $last }
portal-remote-title = Besturing op afstand toestaan?
# { $asks } lists the next three
portal-remote-asks = De app wil { $asks }.
portal-remote-control = { $devices } bedienen
portal-remote-screen = je scherm zien
portal-remote-clipboard = je klembord gebruiken
portal-remote-nothing = De app wil een externe bureaubladsessie zonder apparaten.
portal-capture-title = Overnemen van invoer toestaan?
portal-capture-body = De app wil { $devices } overnemen zodra de aanwijzer voorbij een schermrand duwt, om een andere computer te bedienen. Met Super+Escape krijg je de bediening terug.

## Screenshot
portal-screenshot-title = Een schermafdruk maken
portal-screenshot-subtitle = Kies wat je wilt vastleggen.
portal-screenshot-take = Vastleggen
portal-screenshot-grab = Vastleggen
portal-screenshot-screen = Hele scherm
portal-screenshot-window = Een venster
portal-screenshot-area = Een gebied
portal-screenshot-pointer = Aanwijzer tonen

## Virtual display
portal-virtual-title = Virtueel scherm toevoegen?
portal-virtual-body = De app wil een virtueel scherm toevoegen: je bureaublad loopt door op een nieuw scherm dat alleen de app toont, en vensters kunnen daarheen worden verplaatst.
portal-virtual-add = Toevoegen

## The app’s key in the vault
portal-secret-title = Sleutel van deze app in Bitwarden bewaren?
portal-secret-body = De sleutel versleutelt de wachtwoorden die deze app opslaat. In je Bitwarden-kluis overleeft hij een herinstallatie en is hij gelijk op elke computer waarop je de kluis gebruikt. Er blijft hoe dan ook een kopie in de sleutelbos van deze computer.
portal-secret-keep = In de kluis
portal-secret-local = Alleen op deze computer

## Background
portal-background-title = { $app } draait op de achtergrond
portal-background-body = Er is geen venster open. Mag dit blijven draaien?
portal-background-forbid = Verbieden

## Reminder of a shared screen
portal-reminder-title = { $app } kan je scherm delen zonder het te vragen
portal-reminder-body = { $days ->
    [one] Je hebt dit een dag geleden toegestaan. Blijven toestaan?
   *[other] Je hebt dit { $days } dagen geleden toegestaan. Blijven toestaan?
}
portal-reminder-keep = Behouden
portal-reminder-revoke = Intrekken
portal-reminder-settings = Instellingen openen

## Inhibitors
portal-inhibit-reason = Gevraagd door de toepassing
