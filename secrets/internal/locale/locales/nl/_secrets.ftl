### Prompts for keys and passwords

secrets-allow = Toestaan
secrets-deny = Weigeren
secrets-ok = OK
secrets-cancel = Annuleren
secrets-close = Sluiten
secrets-remember = Onthouden in de aanmeldsleutelbos

## SSH keys
secrets-ssh-unlock-title = SSH-sleutel ontgrendelen
secrets-ssh-unlock-body = Voer de wachtwoordzin van de SSH-sleutel ‘{ $key }’ ({ $fingerprint }) in om ermee te ondertekenen.
secrets-ssh-unlock = Ontgrendelen
secrets-ssh-use-title = SSH-sleutel gebruiken?
secrets-ssh-use-asks = Een programma wil ondertekenen met de SSH-sleutel ‘{ $key }’.
secrets-ssh-fingerprint = Vingerafdruk: { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Sleutelbos ontgrendelen
secrets-keyring-unlock-body = Een toepassing wil de vergrendelde sleutelbos ‘{ $keyring }’ gebruiken.
secrets-keyring-new-title = Nieuw sleutelboswachtwoord
secrets-keyring-new-body = Kies een wachtwoord voor de sleutelbos ‘{ $keyring }’. Het versleutelt de geheimen die erin staan.
secrets-login-changed-title = Je aanmeldwachtwoord is gewijzigd
secrets-login-changed-body = Voer je vorige wachtwoord in om de aanmeldsleutelbos bij te werken. Wil je dat de sleutelbos zijn oude wachtwoord houdt, los van je aanmelding, behoud dan het oude; hij vraagt erom zodra een toepassing hem nodig heeft.
secrets-login-changed-update = Bijwerken
secrets-login-changed-keep = Oude wachtwoord houden

## Bitwarden
secrets-vault-unlock-title = Bitwarden ontgrendelen
secrets-vault-unlock-body = Een toepassing wil een wachtwoord uit je vergrendelde Bitwarden-kluis. Voer je hoofdwachtwoord in.

## Reading a secret of another program
secrets-read-title = Toegang tot een geheim toestaan?
secrets-read-asks = { $program } wil ‘{ $item }’ lezen uit de sleutelbos ‘{ $keyring }’.
secrets-read-unknown-program = Een niet-herkend programma
secrets-read-process = Proces { $pid }
secrets-read-program = Programma: { $path }
secrets-read-owners = Opgeslagen door: { $owners }
secrets-read-always = { $program } altijd toestaan dit te lezen

## GnuPG
secrets-gpg-title = GnuPG-wachtwoordzin
