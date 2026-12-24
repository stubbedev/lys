### Prompts for keys and passwords

secrets-allow = Autoriser
secrets-deny = Refuser
secrets-ok = OK
secrets-cancel = Annuler
secrets-close = Fermer
secrets-remember = Mémoriser dans le trousseau de connexion

## SSH keys
secrets-ssh-unlock-title = Déverrouiller la clé SSH
secrets-ssh-unlock-body = Saisissez la phrase secrète de la clé SSH « { $key } » ({ $fingerprint }) pour signer avec elle.
secrets-ssh-unlock = Déverrouiller
secrets-ssh-use-title = Utiliser la clé SSH ?
secrets-ssh-use-asks = Un programme veut signer avec la clé SSH « { $key } ».
secrets-ssh-fingerprint = Empreinte : { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Déverrouiller le trousseau
secrets-keyring-unlock-body = Une application veut utiliser le trousseau « { $keyring } », qui est verrouillé.
secrets-keyring-new-title = Mot de passe du nouveau trousseau
secrets-keyring-new-body = Choisissez un mot de passe pour le trousseau « { $keyring } ». Il chiffre les secrets qui y sont enregistrés.
secrets-login-changed-title = Votre mot de passe de connexion a changé
secrets-login-changed-body = Saisissez votre ancien mot de passe pour mettre à jour le trousseau de connexion. Pour que le trousseau garde son ancien mot de passe, distinct de votre connexion, conservez l’ancien ; il le demandera quand une application en aura besoin.
secrets-login-changed-update = Mettre à jour
secrets-login-changed-keep = Conserver l’ancien

## Bitwarden
secrets-vault-unlock-title = Déverrouiller Bitwarden
secrets-vault-unlock-body = Une application veut un mot de passe de votre coffre Bitwarden, qui est verrouillé. Saisissez votre mot de passe principal.

## Reading a secret of another program
secrets-read-title = Autoriser l’accès à un secret ?
secrets-read-asks = { $program } veut lire « { $item } » dans le trousseau « { $keyring } ».
secrets-read-unknown-program = Un programme non identifié
secrets-read-process = Processus { $pid }
secrets-read-program = Programme : { $path }
secrets-read-owners = Enregistré par : { $owners }
secrets-read-always = Toujours autoriser { $program } à le lire

## GnuPG
secrets-gpg-title = Phrase secrète GnuPG
