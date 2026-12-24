### Portal Dialogs

portal-unnamed-app = Eine Anwendung
portal-allow = Erlauben
portal-allow-once = Einmal erlauben
portal-allow-chat = Immer für diesen Chat
portal-tool-title = { $tool } erlauben?
portal-permission = Berechtigung
portal-deny = Verweigern
portal-cancel = Abbrechen

## Authentication
portal-auth-title = Authentifizierung erforderlich
portal-auth-submit = Authentifizieren
portal-auth-detail = { $label }: { $value }

## Account information
portal-account-title = Kontoinformationen freigeben?
portal-account-reason = Eine Anwendung fragt nach Ihrem Namen und Ihrem Avatar.
portal-account-share = Freigeben
portal-account-choose-picture = Bild auswählen…
portal-account-remove-picture = Bild entfernen

## Passwords
portal-password = Passwort
portal-password-repeat = Passwort wiederholen
portal-password-wrong = Das Passwort war falsch. Versuchen Sie es erneut.
portal-password-empty = Geben Sie ein Passwort ein.
portal-password-mismatch = Die Passwörter stimmen nicht überein.
portal-password-unlock = Entsperren
portal-password-continue = Weiter

## Wallpaper
portal-wallpaper-title = Als Hintergrundbild festlegen?
portal-wallpaper-set = Festlegen

## USB devices
portal-usb-title = Zugriff auf USB-Geräte erlauben?
portal-usb-body = Die App kann die ausgewählten Geräte verwenden, bis Sie es widerrufen.
portal-usb-read-only = { $device } – nur lesen
portal-usb-read-write = { $device } – lesen und schreiben

## Launchers
portal-install-title = „{ $name }“ installieren?
portal-install-title-unnamed = Starter installieren?
portal-install-target = Öffnet { $address }
portal-install = Installieren

## Applications
portal-open-title = Öffnen mit
portal-open-target = Wählen Sie eine Anwendung, um „{ $target }“ zu öffnen.
portal-open-search = Anwendungen suchen…
portal-open-always = Immer für diesen Dateityp verwenden
portal-open = Öffnen

## Global shortcuts
portal-shortcuts-title = Globale Tastenkürzel
portal-shortcuts-allow = Globale Tastenkürzel erlauben?
portal-shortcuts-in-background = Sie funktionieren, während die App im Hintergrund ist.
portal-shortcuts-unidentified = Diese App konnte nicht erkannt werden, daher gelten sie nur, bis sie diese Sitzung schließt.
portal-shortcuts-none = Diese App hat keine Tastenkürzel.
portal-shortcuts-config-keys = Ihre Tasten legen Sie in den Tastenbelegungen Ihres Compositors fest.
portal-shortcuts-config-bind = In Ihrem Compositor belegen
portal-shortcuts-line = • { $shortcut }: { $keys }
portal-shortcuts-used-here = { $shortcut } verwendet { $keys } bereits
portal-shortcuts-used = Ein anderes Tastenkürzel verwendet { $keys } bereits.
portal-shortcuts-refused = { $keys } kann kein globales Tastenkürzel sein.
portal-shortcuts-unknown-key = { $keys } ist keine Taste für ein Tastenkürzel.
portal-shortcuts-save = Speichern
portal-shortcuts-done = Fertig
portal-shortcuts-close = Schließen

## Remote control and input capture
portal-device-keyboard = Ihre Tastatur
portal-device-pointer = Ihren Zeiger
portal-device-touchscreen = Ihren Touchscreen
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } und { $last }
portal-remote-title = Fernsteuerung erlauben?
# { $asks } lists the next three
portal-remote-asks = Sie möchte { $asks }.
portal-remote-control = { $devices } steuern
portal-remote-screen = Ihren Bildschirm sehen
portal-remote-clipboard = Ihre Zwischenablage verwenden
portal-remote-nothing = Sie möchte eine Fernsteuerungssitzung ohne Geräte.
portal-capture-title = Übernahme der Eingabe erlauben?
portal-capture-body = Sie möchte { $devices } übernehmen, sobald der Zeiger über einen Bildschirmrand hinausgeschoben wird, um damit einen anderen Computer zu steuern. Super+Escape holt sie zurück.

## Screenshot
portal-screenshot-title = Bildschirmfoto aufnehmen
portal-screenshot-subtitle = Wählen Sie, was aufgenommen wird.
portal-screenshot-take = Aufnehmen
portal-screenshot-grab = Bereich
portal-screenshot-screen = Ganzer Bildschirm
portal-screenshot-window = Ein Fenster
portal-screenshot-area = Ein Ausschnitt
portal-screenshot-pointer = Zeiger anzeigen

## Virtual display
portal-virtual-title = Virtuellen Bildschirm hinzufügen?
portal-virtual-body = Sie möchte einen virtuellen Bildschirm hinzufügen: Ihr Schreibtisch wird um einen neuen Bildschirm erweitert, den nur sie anzeigt, und Fenster können dorthin verschoben werden.
portal-virtual-add = Hinzufügen

## The app’s key in the vault
portal-secret-title = Schlüssel dieser App in Bitwarden aufbewahren?
portal-secret-body = Der Schlüssel verschlüsselt die Passwörter, die diese App speichert. In Ihrem Bitwarden-Tresor übersteht er eine Neuinstallation und ist auf jedem Computer derselbe, auf dem Sie den Tresor verwenden. Eine Kopie bleibt in jedem Fall im Schlüsselbund dieses Computers.
portal-secret-keep = Im Tresor
portal-secret-local = Nur auf diesem Computer

## Background
portal-background-title = { $app } läuft im Hintergrund
portal-background-body = Es ist kein Fenster geöffnet. Darf es weiterlaufen?
portal-background-forbid = Verbieten

## Reminder of a shared screen
portal-reminder-title = { $app } kann Ihren Bildschirm ohne Nachfrage freigeben
portal-reminder-body = { $days ->
    [one] Sie haben es vor einem Tag erlaubt. Weiterhin erlauben?
   *[other] Sie haben es vor { $days } Tagen erlaubt. Weiterhin erlauben?
}
portal-reminder-keep = Beibehalten
portal-reminder-revoke = Widerrufen
portal-reminder-settings = Einstellungen öffnen

## Inhibitors
portal-inhibit-reason = Von der Anwendung angefordert
