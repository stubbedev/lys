### Prompts for keys and passwords

secrets-allow = Erlauben
secrets-deny = Verweigern
secrets-ok = OK
secrets-cancel = Abbrechen
secrets-close = Schließen
secrets-remember = Im Anmeldeschlüsselbund merken

## SSH keys
secrets-ssh-unlock-title = SSH-Schlüssel entsperren
secrets-ssh-unlock-body = Geben Sie die Passphrase des SSH-Schlüssels „{ $key }“ ({ $fingerprint }) ein, um damit zu signieren.
secrets-ssh-unlock = Entsperren
secrets-ssh-use-title = SSH-Schlüssel verwenden?
secrets-ssh-use-asks = Ein Programm möchte mit dem SSH-Schlüssel „{ $key }“ signieren.
secrets-ssh-fingerprint = Fingerabdruck: { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Schlüsselbund entsperren
secrets-keyring-unlock-body = Eine Anwendung möchte den gesperrten Schlüsselbund „{ $keyring }“ verwenden.
secrets-keyring-new-title = Neues Schlüsselbundpasswort
secrets-keyring-new-body = Wählen Sie ein Passwort für den Schlüsselbund „{ $keyring }“. Es verschlüsselt die darin gespeicherten Geheimnisse.
secrets-login-changed-title = Ihr Anmeldepasswort wurde geändert
secrets-login-changed-body = Geben Sie Ihr bisheriges Passwort ein, um den Anmeldeschlüsselbund zu aktualisieren. Soll der Schlüsselbund unabhängig von Ihrer Anmeldung sein altes Passwort behalten, behalten Sie das alte Passwort bei; er fragt dann danach, wenn eine Anwendung ihn braucht.
secrets-login-changed-update = Aktualisieren
secrets-login-changed-keep = Altes Passwort behalten

## Bitwarden
secrets-vault-unlock-title = Bitwarden entsperren
secrets-vault-unlock-body = Eine Anwendung möchte ein Passwort aus Ihrem gesperrten Bitwarden-Tresor. Geben Sie Ihr Master-Passwort ein.

## Reading a secret of another program
secrets-read-title = Zugriff auf ein Geheimnis erlauben?
secrets-read-asks = { $program } möchte „{ $item }“ aus dem Schlüsselbund „{ $keyring }“ lesen.
secrets-read-unknown-program = Ein nicht erkanntes Programm
secrets-read-process = Prozess { $pid }
secrets-read-program = Programm: { $path }
secrets-read-owners = Gespeichert von: { $owners }
secrets-read-always = { $program } immer das Lesen erlauben

## GnuPG
secrets-gpg-title = GnuPG-Passphrase
