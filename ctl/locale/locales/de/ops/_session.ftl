### lysctl session

session-summary = Die Sitzung sperren, abmelden und den Rechner in Bereitschaft versetzen oder ausschalten
session-service = die Sitzung
session-service-login-manager = der Login-Manager
session-error-no-sleep = logind kennt keinen Ruhezustand namens { $value }

## lock
session-lock = Die Sitzung sperren und zurückkehren, sobald sie gesperrt ist
session-lock-help = Es schlägt fehl, und die Sitzung bleibt entsperrt, solange login.lock.enabled aus ist oder wenn der Compositor die Sperre ablehnt.

## logout
session-logout = Von der Sitzung abmelden
session-logout-help = lys-wm beendet sich, wenn es läuft. Andernfalls beendet logind die Sitzung des Aufrufers oder, wenn er keine hat, die grafische.
session-logout-confirm = Abmelden und alle Apps der Sitzung schließen?

## suspend
session-suspend = Den Rechner in Bereitschaft versetzen oder in den Ruhezustand
session-suspend-help = { $auto } versetzt in Bereitschaft und später in den Ruhezustand, wo logind das ohne Nachfrage erlaubt. Wie die Leerlaufregel und das Ausschaltmenü schlafen, legt idle.suspend-action fest.
session-suspend-how = Wie geschlafen wird
session-suspend-example-1 = den Arbeitsspeicher auf die Festplatte schreiben und ausschalten

## reboot
session-reboot = Den Rechner neu starten
session-reboot-confirm = Den Rechner neu starten und alle Apps schließen?

## shutdown
session-shutdown = Den Rechner ausschalten
session-shutdown-confirm = Den Rechner ausschalten und alle Apps schließen?
