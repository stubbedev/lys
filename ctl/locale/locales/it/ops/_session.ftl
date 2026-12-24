### lysctl session

session-summary = Bloccare la sessione, uscire, e sospendere o spegnere la macchina
session-service = la sessione
session-service-login-manager = il gestore degli accessi
session-error-no-sleep = logind non ha nessuna sospensione chiamata { $value }

## lock
session-lock = Blocca la sessione, e ritorna quando è bloccata
session-lock-help = Fallisce, e la sessione non viene bloccata, finché login.lock.enabled è disattivato o se il compositor rifiuta il blocco.

## logout
session-logout = Esce dalla sessione
session-logout-help = lys-wm termina se è in esecuzione. Altrimenti logind termina la sessione del chiamante, o quella grafica se il chiamante non ne ha.
session-logout-confirm = Uscire e chiudere tutte le app della sessione?

## suspend
session-suspend = Sospende la macchina, o la iberna
session-suspend-help = { $auto } sospende, e iberna più tardi dove logind lo consente senza chiedere. Il modo in cui la politica di inattività e il menu di spegnimento sospendono è idle.suspend-action.
session-suspend-how = Come sospendere
session-suspend-example-1 = scrivi la memoria sul disco e spegni

## reboot
session-reboot = Riavvia la macchina
session-reboot-confirm = Riavviare la macchina e chiudere tutte le app?

## shutdown
session-shutdown = Spegne la macchina
session-shutdown-confirm = Spegnere la macchina e chiudere tutte le app?
