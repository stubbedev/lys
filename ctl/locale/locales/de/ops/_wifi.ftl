### lysctl wifi

wifi-summary = Die WLANs in der Umgebung des Computers und die gespeicherten
wifi-connected = verbunden
wifi-saved = gespeichert
wifi-new = neu
wifi-label-network = Netzwerk
wifi-label-signal = Signal
wifi-label-security = Sicherheit
wifi-label-wifi = WLAN
wifi-error-no-wifi = dieser Computer hat kein WLAN
wifi-error-off = WLAN ist aus; wifi power schaltet es ein
wifi-error-not-in-range = das Netzwerk ist nicht in Reichweite: { $name }
wifi-error-passphrase-needed = ein gesichertes Netzwerk braucht ein Passwort: { $name }; geben Sie die Passphrase an
wifi-error-open = ein offenes Netzwerk nimmt kein Passwort: { $name }
wifi-error-enterprise-sign-in = ein nicht gespeichertes Enterprise-Netzwerk meldet sich mit EAP-Einstellungen an: { $name }; treten Sie ihm über das Netzwerkmenü bei
wifi-error-enterprise-password = ein Enterprise-Netzwerk meldet sich mit EAP-Einstellungen an, nicht mit einem Passwort allein: { $name }; treten Sie ihm über das Netzwerkmenü bei
wifi-error-security-not-hidden = nur ein verborgenes Netzwerk verrät nicht, wie es gesichert ist; geben Sie an, dass es verborgen ist, oder lassen Sie die Sicherheit weg
wifi-error-no-saved-network = kein gespeichertes Netzwerk heißt { $name }

## status
wifi-status = Zeigen, ob WLAN an ist und mit welchem Netzwerk es verbunden ist

## watch
wifi-watch = Den Status jetzt ausgeben und wenn das WLAN das Netzwerk wechselt
wifi-watch-help = Ein Signal, das nur stärker oder schwächer wird, gibt nichts aus.

## power
wifi-power = Ausgeben, ob WLAN an ist, oder es ein- oder ausschalten
wifi-power-help = Ohne STATE wird der Zustand ausgegeben.
wifi-power-state = Ein- oder ausschalten oder zwischen beidem wechseln

## list
wifi-list = Die Netzwerke in Reichweite und die gespeicherten auflisten
wifi-list-help = Die Netzwerke in Reichweite sind die zuletzt gehörten; scan sucht neu.
wifi-list-empty = Es gibt keine Netzwerke.

## scan
wifi-scan = Nach Netzwerken suchen und die in Reichweite auflisten
wifi-scan-empty = Kein Netzwerk ist in Reichweite.

## connect
wifi-connect = Mit einem Netzwerk verbinden
wifi-connect-help = Ein gespeichertes Netzwerk braucht keine Passphrase; eine angegebene ersetzt die gespeicherte. Einem Netzwerk, das sich mit einem Konto anmeldet, treten Sie zuerst über das Netzwerkmenü bei und danach über seinen Namen.
wifi-connect-example-1 = einem Netzwerk beitreten und nach seiner Passphrase fragen
wifi-connect-example-2 = einem verborgenen Netzwerk mit der Passphrase aus einer Datei beitreten
wifi-connect-network = Der Name des Netzwerks
wifi-connect-passphrase = Die Passphrase des Netzwerks
wifi-connect-hidden = Nach einem Netzwerk suchen, das seinen Namen verbirgt
wifi-connect-security = Wie ein verborgenes Netzwerk gesichert ist, { $default }, wenn es eine Passphrase hat

## disconnect
wifi-disconnect = Das Netzwerk verlassen, es bleibt gespeichert
wifi-disconnected = getrennt

## forget
wifi-forget = Ein gespeichertes Netzwerk und seine Passphrase löschen
wifi-forget-network = Der Name eines gespeicherten Netzwerks
wifi-forget-confirm = Das Netzwerk { $name } und seine Passphrase vergessen?
wifi-forgot = { $name } vergessen
