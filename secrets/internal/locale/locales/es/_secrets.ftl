### Prompts for keys and passwords

secrets-allow = Permitir
secrets-deny = Denegar
secrets-ok = Aceptar
secrets-cancel = Cancelar
secrets-close = Cerrar
secrets-remember = Recordar en el llavero de inicio de sesión

## SSH keys
secrets-ssh-unlock-title = Desbloquear la clave SSH
secrets-ssh-unlock-body = Introduzca la frase de contraseña de la clave SSH «{ $key }» ({ $fingerprint }) para firmar con ella.
secrets-ssh-unlock = Desbloquear
secrets-ssh-use-title = ¿Usar la clave SSH?
secrets-ssh-use-asks = Un programa quiere firmar con la clave SSH «{ $key }».
secrets-ssh-fingerprint = Huella: { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Desbloquear el llavero
secrets-keyring-unlock-body = Una aplicación quiere usar el llavero «{ $keyring }», que está bloqueado.
secrets-keyring-new-title = Contraseña del llavero nuevo
secrets-keyring-new-body = Elija una contraseña para el llavero «{ $keyring }». Cifra los secretos guardados en él.
secrets-login-changed-title = Su contraseña de inicio de sesión ha cambiado
secrets-login-changed-body = Introduzca su contraseña anterior para actualizar el llavero de inicio de sesión. Si prefiere que el llavero siga con su contraseña antigua, aparte de su inicio de sesión, conserve la antigua; la pedirá cuando una aplicación lo necesite.
secrets-login-changed-update = Actualizar
secrets-login-changed-keep = Conservar la antigua

## Bitwarden
secrets-vault-unlock-title = Desbloquear Bitwarden
secrets-vault-unlock-body = Una aplicación quiere una contraseña de su bóveda de Bitwarden, que está bloqueada. Introduzca su contraseña maestra.

## Reading a secret of another program
secrets-read-title = ¿Permitir el acceso a un secreto?
secrets-read-asks = { $program } quiere leer «{ $item }» del llavero «{ $keyring }».
secrets-read-unknown-program = Un programa sin identificar
secrets-read-process = Proceso { $pid }
secrets-read-program = Programa: { $path }
secrets-read-owners = Guardado por: { $owners }
secrets-read-always = Permitir siempre que { $program } lo lea

## GnuPG
secrets-gpg-title = Frase de contraseña de GnuPG
