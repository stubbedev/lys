### lysctl secret

secret-summary = Die Passwörter und Schlüssel im Schlüsselbund
secret-service = der Schlüsselbund
secret-locked = gesperrt
secret-unlocked = entsperrt
secret-kept = gespeichert
secret-deleted = gelöscht
secret-label-label = Bezeichnung
secret-label-attributes = Attribute
secret-label-secrets = Geheimnisse
secret-param-item = Die Bezeichnung oder der Pfad eines Geheimnisses, wie list sie anzeigt
secret-error-no-collection = keine Sammlung heißt { $name }
secret-error-no-secret = kein Geheimnis heißt { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } Geheimnisse heißen { $name }; nennen Sie eines davon über seinen Pfad
    }
secret-error-not-text = das Geheimnis ist kein Text, und JSON kann nur Text aufnehmen
secret-error-not-attribute = { $name } hat nicht die Form NAME=VALUE
secret-error-not-path = { $name } ist kein Pfad im Schlüsselbund
secret-error-empty-label = die Bezeichnung ist leer

## list
secret-list = Die Geheimnisse auflisten, ohne ihren Inhalt
secret-list-help = Von den Geheimnissen einer gesperrten Sammlung ist nur der Pfad zu sehen.
secret-list-query = Nur die, deren Bezeichnung, Pfad oder Attribute dies enthalten
secret-list-collection = Nur die einer Sammlung, angegeben über ihre Bezeichnung oder ihren Pfad
secret-list-empty = In den entsperrten Sammlungen wurden keine Geheimnisse gefunden.

## get
secret-get = Den Inhalt eines Geheimnisses ausgeben
secret-get-help = Ein gesperrter Schlüsselbund wird zuerst entsperrt; dabei wird nach seinem Passwort gefragt.

## set
secret-set = Ein Geheimnis im Schlüsselbund speichern
secret-set-help = Ein Geheimnis mit denselben Attributen wird ersetzt. Ohne Attribute unterscheidet die Bezeichnung die Geheimnisse.
secret-set-label = Wie das Geheimnis heißen soll
secret-set-value = Was es enthält
secret-set-attribute = Ein NAME=VALUE, über das es sich finden lässt, beliebig oft
secret-set-example-1 = nach dem Passwort fragen und es speichern
secret-set-example-2 = es dort speichern, wo Programme nach diesem Attribut suchen

## remove
secret-remove = Ein Geheimnis aus dem Schlüsselbund löschen
secret-remove-confirm = Das Geheimnis { $name } endgültig löschen?

## collections
secret-collections = Die Sammlungen auflisten, die die Geheimnisse enthalten
secret-collections-empty = Es gibt keine Sammlungen.
