### lysctl login

login-summary = La schermata di accesso, e il passaggio a un altro utente
login-service-display-manager = il display manager
login-service-lock-screen = la schermata di blocco
login-error-run = esegui { $program } { $mode }

## switch-user
login-switch-user = Blocca le sessioni in esecuzione e mostra la schermata di accesso per un altro utente
login-switch-user-help = Possono farlo solo root e gli utenti con una sessione avviata dalla schermata di accesso.

## apply-config
login-apply-config = Applica alla schermata di accesso le impostazioni di accesso di un file
login-apply-config-help = Il file contiene una tabella login, o le sue chiavi al livello principale. La risposta indica il file in cui è stata scritta la modifica. Senza una sessione avviata dalla schermata di accesso, polkit chiede un amministratore. Dove greetd gestisce la schermata di accesso, root la modifica con { $program } apply-config.
login-apply-config-file = Il file YAML
login-apply-config-example-1 = mostra cosa imposta greeter.yaml nella prossima schermata di accesso

## record-cursor
login-record-cursor = Fa mostrare alla prossima schermata di accesso il cursore di questa sessione
login-record-cursor-help = Legge XCURSOR_THEME, e XCURSOR_SIZE o HYPRCURSOR_SIZE. { $shell } lo fa all’avvio.
login-record-cursor-none = La sessione non indica alcun cursore, quindi non è stato salvato nulla

## check-pam
login-check-pam = Verifica che la schermata di blocco possa sbloccarti tramite un servizio PAM
login-check-pam-help = Non chiede alcuna password e non conta alcun tentativo fallito. Fallisce indicando il motivo quando il servizio non può.
login-check-pam-service = Il servizio PAM
login-check-pam-example-1 = verifica il servizio prima che login.lock.pam-service lo indichi
