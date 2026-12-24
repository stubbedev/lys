### lysctl vault

vault-summary = Der Bitwarden-Tresor
vault-service = der Tresor
vault-now = jetzt
vault-the-vault = Der Tresor
vault-locked = gesperrt
vault-label-items = Einträge
vault-label-synced = Synchronisiert
vault-label-syncing = Synchronisierung
vault-label-error = Fehler
vault-label-username = Benutzername
vault-label-fields = Felder
vault-error-no-field = { $name } hat kein Feld, das ausgegeben werden kann
vault-error-no-item = kein Eintrag heißt { $name }
vault-error-several-items =
    { $count ->
       *[other] { $count } Einträge heißen { $name }; nennen Sie einen davon über seine ID
    }
vault-error-reprompt = geben Sie das Master-Passwort an

## status
vault-status = Anzeigen, ob der Tresor offen ist und für welches Konto

## list
vault-list = Die Einträge des Tresors auflisten, ohne ihren Inhalt
vault-list-query = Nur Einträge mit diesen Wörtern im Namen, Benutzernamen, Ordner oder in den Adressen
vault-list-empty = Keine Einträge gefunden.

## get
vault-get = Ein Feld eines Eintrags ausgeben
vault-get-help = Ohne FIELD ist es das erste Feld des Eintrags, bei einer Anmeldung das Passwort.
vault-get-item = Der Name oder die ID eines Eintrags, wie list sie anzeigt
vault-get-field = Was davon ausgegeben wird
vault-get-password = Das Master-Passwort, für einen Eintrag, der danach fragt
vault-get-example-1 = den Code für diesen Moment ausgeben
vault-get-example-2 = nach dem Master-Passwort fragen, das ein geschützter Eintrag braucht

## lock
vault-lock = Den Tresor sperren

## sync
vault-sync = Den offenen Tresor erneut von seinem Server abrufen
