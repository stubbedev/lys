### lysctl secret

secret-summary = De wachtwoorden en sleutels in de sleutelbos
secret-service = de sleutelbos
secret-locked = vergrendeld
secret-unlocked = ontgrendeld
secret-kept = bewaard
secret-deleted = verwijderd
secret-label-label = Label
secret-label-attributes = Attributen
secret-label-secrets = Geheimen
secret-param-item = Het label of het pad van een geheim, zoals list ze toont
secret-error-no-collection = geen verzameling heet { $name }
secret-error-no-secret = geen geheim heet { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } geheimen heten { $name }; geef er een aan met zijn pad
    }
secret-error-not-text = het geheim is geen tekst, en JSON kan alleen tekst bevatten
secret-error-not-attribute = { $name } heeft niet de vorm NAME=VALUE
secret-error-not-path = { $name } is geen pad in de sleutelbos
secret-error-empty-label = het label is leeg

## list
secret-list = De geheimen tonen, zonder wat ze bevatten
secret-list-help = Van de geheimen in een vergrendelde verzameling is alleen het pad te zien.
secret-list-query = Alleen die waarvan het label, het pad of de attributen dit bevatten
secret-list-collection = Alleen die van een verzameling, aangegeven met haar label of pad
secret-list-empty = Er zijn geen geheimen gevonden in de ontgrendelde verzamelingen.

## get
secret-get = Tonen wat een geheim bevat
secret-get-help = Een vergrendelde sleutelbos wordt eerst ontgrendeld; daarbij wordt om het wachtwoord gevraagd.

## set
secret-set = Een geheim in de sleutelbos bewaren
secret-set-help = Een geheim met dezelfde attributen wordt vervangen. Zonder attributen onderscheidt het label de geheimen.
secret-set-label = Hoe het geheim moet heten
secret-set-value = Wat het bevat
secret-set-attribute = Een NAME=VALUE om het mee te vinden, zo vaak als nodig
secret-set-example-1 = om het wachtwoord vragen en het bewaren
secret-set-example-2 = het bewaren waar programma’s naar dat attribuut zoeken

## remove
secret-remove = Een geheim uit de sleutelbos verwijderen
secret-remove-confirm = Het geheim { $name } definitief verwijderen?

## collections
secret-collections = De verzamelingen met de geheimen tonen
secret-collections-empty = Er zijn geen verzamelingen.
