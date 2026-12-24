### lysctl login

login-summary = Der Anmeldebildschirm und der Wechsel zu einem anderen Benutzer
login-service-display-manager = der Display-Manager
login-service-lock-screen = der Sperrbildschirm
login-error-run = { $program } { $mode } ausführen

## switch-user
login-switch-user = Die laufenden Sitzungen sperren und den Anmeldebildschirm für einen anderen Benutzer zeigen
login-switch-user-help = Das dürfen nur root und Benutzer mit einer Sitzung, die vom Anmeldebildschirm gestartet wurde.

## apply-config
login-apply-config = Den Anmeldebildschirm auf die Anmeldeeinstellungen einer Datei umstellen
login-apply-config-help = Die Datei enthält eine login-Tabelle oder deren Schlüssel auf oberster Ebene. Die Antwort nennt die Datei, in die die Änderung geschrieben wurde. Ohne eine vom Anmeldebildschirm gestartete Sitzung fragt polkit nach einem Administrator. Wo greetd den Anmeldebildschirm betreibt, ändert root ihn mit { $program } apply-config.
login-apply-config-file = Die YAML-Datei
login-apply-config-example-1 = anzeigen, was greeter.yaml auf dem nächsten Anmeldebildschirm festlegt

## record-cursor
login-record-cursor = Den nächsten Anmeldebildschirm den Mauszeiger dieser Sitzung zeigen lassen
login-record-cursor-help = Es liest XCURSOR_THEME und XCURSOR_SIZE oder HYPRCURSOR_SIZE. { $shell } tut das beim Start.
login-record-cursor-none = Die Sitzung nennt keinen Mauszeiger, daher wurde nichts gespeichert

## check-pam
login-check-pam = Prüfen, ob der Sperrbildschirm Sie über einen PAM-Dienst entsperren kann
login-check-pam-help = Es fragt nach keinem Passwort und zählt keinen Fehlversuch. Kann der Dienst es nicht, schlägt es mit dem Grund fehl.
login-check-pam-service = Der PAM-Dienst
login-check-pam-example-1 = den Dienst prüfen, bevor login.lock.pam-service ihn nennt
