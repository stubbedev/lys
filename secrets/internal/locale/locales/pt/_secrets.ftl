### Prompts for keys and passwords

secrets-allow = Permitir
secrets-deny = Negar
secrets-ok = OK
secrets-cancel = Cancelar
secrets-close = Fechar
secrets-remember = Lembrar no porta-chaves de início de sessão

## SSH keys
secrets-ssh-unlock-title = Desbloquear a chave SSH
secrets-ssh-unlock-body = Introduza a frase-passe da chave SSH «{ $key }» ({ $fingerprint }) para assinar com ela.
secrets-ssh-unlock = Desbloquear
secrets-ssh-use-title = Usar a chave SSH?
secrets-ssh-use-asks = Um programa quer assinar com a chave SSH «{ $key }».
secrets-ssh-fingerprint = Impressão digital: { $fingerprint }

## Keyrings
secrets-keyring-unlock-title = Desbloquear o porta-chaves
secrets-keyring-unlock-body = Uma aplicação quer usar o porta-chaves «{ $keyring }», que está bloqueado.
secrets-keyring-new-title = Palavra-passe do novo porta-chaves
secrets-keyring-new-body = Escolha uma palavra-passe para o porta-chaves «{ $keyring }». Cifra os segredos nele guardados.
secrets-login-changed-title = A sua palavra-passe de início de sessão mudou
secrets-login-changed-body = Introduza a palavra-passe anterior para atualizar o porta-chaves de início de sessão. Para o porta-chaves manter a palavra-passe antiga, à parte do início de sessão, mantenha a antiga; ser-lhe-á pedida quando uma aplicação precisar dele.
secrets-login-changed-update = Atualizar
secrets-login-changed-keep = Manter a antiga

## Bitwarden
secrets-vault-unlock-title = Desbloquear o Bitwarden
secrets-vault-unlock-body = Uma aplicação quer uma palavra-passe do seu cofre Bitwarden, que está bloqueado. Introduza a sua palavra-passe mestra.

## Reading a secret of another program
secrets-read-title = Permitir o acesso a um segredo?
secrets-read-asks = { $program } quer ler «{ $item }» do porta-chaves «{ $keyring }».
secrets-read-unknown-program = Um programa não identificado
secrets-read-process = Processo { $pid }
secrets-read-program = Programa: { $path }
secrets-read-owners = Guardado por: { $owners }
secrets-read-always = Permitir sempre que { $program } o leia

## GnuPG
secrets-gpg-title = Frase-passe do GnuPG
