### lysctl account

account-summary = Die Konten der Mail, Kalender und Kontakte
account-service = die Konten
account-label-provider = Anbieter
account-label-services = Verwendet für
account-label-imap = Posteingangsserver
account-label-smtp = Postausgangsserver
account-label-caldav = Kalender
account-label-carddav = Kontakte
account-label-synced = Zuletzt synchronisiert
account-label-client = Client-ID
account-label-guide = Anleitung
account-param-service = Der Dienst
account-param-password = Das Passwort des Kontos
account-empty = Es ist kein Konto eingerichtet.

## list
account-list = Die Konten auflisten und wie es ihren Diensten geht

## show
account-show = Ein Konto mit seinen Servern zeigen

## add
account-add = Ein Konto anhand seiner Adresse hinzufügen
account-add-help = Die Server werden gesucht; nur die, die nicht gefunden werden, müssen angegeben werden. Ein Konto von Google oder Microsoft 365 braucht kein Passwort: Melden Sie sich danach mit sign-in an.
account-add-example = Mail und Kalender einrichten und nach dem Passwort fragen
account-add-address = Die E-Mail-Adresse
account-add-name = Wie das Konto heißt, sonst wie seine Adresse
account-add-person = Ihr Name, wie Empfänger ihn sehen
account-add-service = Wofür das Konto verwendet wird, so oft wie nötig; ohne Angabe für Mail
account-add-mail-server = Der Server für { $protocol }, als HOST oder HOST:PORT; der Port von STARTTLS wählt es
account-add-dav-server = Die https-Adresse des Servers für { $protocol }
account-add-username = Der Benutzername bei den Servern, ohne Angabe die Adresse
account-added = hinzugefügt
account-added-sign-in = hinzugefügt; sign-in meldet Sie an
account-error-no-server = für { $address } wurde kein { $protocol }-Server gefunden; geben Sie ihn mit { $flag } an
account-error-no-password = dieses Konto braucht sein Passwort: { $flag }
account-error-bad-server = { $value } ist kein HOST oder HOST:PORT
account-error-bad-name = { $name } enthält keine Buchstaben a bis z oder Ziffern
account-error-taken = ein Konto mit der ID { $name } gibt es schon

## remove
account-remove = Ein Konto mit seinen Passwörtern und seiner Anmeldung vergessen
account-remove-confirm = Das Konto { $name } mit seinen Passwörtern vergessen?
account-removed = vergessen

## use
account-use = Einen Dienst eines Kontos ein- oder ausschalten
account-use-help = Ein Server, der dafür fehlt, wird gesucht. Darf die Anmeldung den Dienst noch nicht nutzen, fragt das nächste sign-in danach.
account-use-state = Ob das Konto dafür verwendet wird

## password
account-password = Das Passwort eines Kontos ändern
account-password-service = Nur für diesen Dienst, der dann sein eigenes Passwort hat
account-password-kept = Passwort gespeichert

## sign-in
account-sign-in = Die Anmeldung bei einem Konto im Browser beginnen
account-sign-in-help = Es gibt die Adresse der Seite aus, auf der Sie sich anmelden. Die Dienste des Kontos verbinden sich, sobald das dort erledigt ist; list zeigt ihren Zustand.

## sync
account-sync = Ein Konto jetzt synchronisieren
account-sync-help = Es kehrt zurück, sobald die Dienste des Kontos mit der Suche begonnen haben, nicht erst, wenn sie fertig sind; list zeigt ihren Zustand.
account-syncing = sucht nach Änderungen

## clients
account-clients = Die OAuth-Clients auflisten, über die Konten sich anmelden
account-clients-empty = Bei keinem Anbieter meldet man sich so an.

## set-client
account-set-client = Den OAuth-Client eines Anbieters festlegen
account-set-client-help = lys hat keinen eigenen Client. clients zeigt die Anleitung, wie man einen bekommt.
account-set-client-provider = Der Anbieter, wie clients ihn zeigt
account-set-client-id = Die Client-ID
account-set-client-secret = Das Client-Geheimnis, wenn der Anbieter eines ausgibt

## watch
account-watch = Die Konten und ihren Zustand ausgeben, jetzt und wenn sich das ändert
