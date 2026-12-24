### Prompts for keys and passwords

secrets-allow = Consenti
secrets-deny = Nega
secrets-ok = OK
secrets-cancel = Annulla
secrets-close = Chiudi
secrets-remember = Ricorda nel portachiavi di accesso

## SSH keys
secrets-ssh-unlock-title = Sblocca la chiave SSH
secrets-ssh-unlock-body = Inserisci la passphrase della chiave SSH «{ $key }» ({ $fingerprint }) per firmare.
secrets-ssh-unlock = Sblocca
secrets-ssh-use-title = Usare la chiave SSH?
secrets-ssh-use-asks = Un programma vuole firmare con la chiave SSH «{ $key }».
secrets-ssh-fingerprint = Impronta: { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Sblocca il portachiavi
secrets-keyring-unlock-body = Un’applicazione vuole usare il portachiavi «{ $keyring }», che è bloccato.
secrets-keyring-new-title = Password del nuovo portachiavi
secrets-keyring-new-body = Scegli una password per il portachiavi «{ $keyring }». Cifra i segreti che contiene.
secrets-login-changed-title = La tua password di accesso è cambiata
secrets-login-changed-body = Inserisci la password precedente per aggiornare il portachiavi di accesso. Per lasciare al portachiavi la vecchia password, separata dall’accesso, mantieni la vecchia; te la chiederà quando un’applicazione ne avrà bisogno.
secrets-login-changed-update = Aggiorna
secrets-login-changed-keep = Mantieni la vecchia

## Bitwarden
secrets-vault-unlock-title = Sblocca Bitwarden
secrets-vault-unlock-body = Un’applicazione vuole una password dalla tua cassaforte Bitwarden, che è bloccata. Inserisci la password principale.

## Reading a secret of another program
secrets-read-title = Consentire l’accesso a un segreto?
secrets-read-asks = { $program } vuole leggere «{ $item }» dal portachiavi «{ $keyring }».
secrets-read-unknown-program = Un programma non identificato
secrets-read-process = Processo { $pid }
secrets-read-program = Programma: { $path }
secrets-read-owners = Salvato da: { $owners }
secrets-read-always = Consenti sempre a { $program } di leggerlo

## GnuPG
secrets-gpg-title = Passphrase di GnuPG
