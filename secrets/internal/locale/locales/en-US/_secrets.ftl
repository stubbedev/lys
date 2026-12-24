### Prompts for keys and passwords

secrets-allow = Allow
secrets-deny = Deny
secrets-ok = OK
secrets-cancel = Cancel
secrets-close = Close
secrets-remember = Remember in the login keyring

## SSH keys
secrets-ssh-unlock-title = Unlock SSH key
secrets-ssh-unlock-body = Enter the passphrase of the SSH key “{ $key }” ({ $fingerprint }) to sign with it.
secrets-ssh-unlock = Unlock
secrets-ssh-use-title = Use SSH key?
secrets-ssh-use-asks = A program wants to sign with the SSH key “{ $key }”.
secrets-ssh-fingerprint = Fingerprint: { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Unlock keyring
secrets-keyring-unlock-body = An application wants to use the “{ $keyring }” keyring, which is locked.
secrets-keyring-new-title = New keyring password
secrets-keyring-new-body = Choose a password for the “{ $keyring }” keyring. It encrypts the secrets stored in it.
secrets-login-changed-title = Your login password changed
secrets-login-changed-body = Enter your previous password to update the login keyring. To keep the keyring on its old password, apart from your login, keep the old password; it then asks for that password when an application needs it.
secrets-login-changed-update = Update
secrets-login-changed-keep = Keep the old password

## Bitwarden
secrets-vault-unlock-title = Unlock Bitwarden
secrets-vault-unlock-body = An application wants a password from your Bitwarden vault, which is locked. Enter your master password.

## Reading a secret of another program
secrets-read-title = Allow access to a secret?
secrets-read-asks = { $program } wants to read “{ $item }” from the “{ $keyring }” keyring.
secrets-read-unknown-program = A program that could not be identified
secrets-read-process = Process { $pid }
secrets-read-program = Program: { $path }
secrets-read-owners = Stored by: { $owners }
secrets-read-always = Always allow { $program } to read it

## GnuPG
secrets-gpg-title = GnuPG passphrase
