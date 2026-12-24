### lysctl wifi

wifi-summary = Les réseaux sans fil autour de l’ordinateur et ceux enregistrés
wifi-connected = connecté
wifi-saved = enregistré
wifi-new = nouveau
wifi-label-network = Réseau
wifi-label-signal = Signal
wifi-label-security = Sécurité
wifi-label-wifi = Wi-Fi
wifi-error-no-wifi = cet ordinateur n’a pas de Wi-Fi
wifi-error-off = le Wi-Fi est éteint ; wifi power l’allume
wifi-error-not-in-range = le réseau est hors de portée : { $name }
wifi-error-passphrase-needed = un réseau sécurisé demande un mot de passe : { $name } ; donnez la phrase secrète
wifi-error-open = un réseau ouvert ne prend pas de mot de passe : { $name }
wifi-error-enterprise-sign-in = un réseau d’entreprise non enregistré se connecte avec des paramètres EAP : { $name } ; rejoignez-le depuis le menu réseau
wifi-error-enterprise-password = un réseau d’entreprise se connecte avec des paramètres EAP, pas avec un mot de passe seul : { $name } ; rejoignez-le depuis le menu réseau
wifi-error-security-not-hidden = seul un réseau masqué ne dit pas comment il est sécurisé ; indiquez qu’il est masqué, ou omettez la sécurité
wifi-error-no-saved-network = aucun réseau enregistré ne s’appelle { $name }

## status
wifi-status = Afficher si le Wi-Fi est allumé et le réseau auquel il est connecté

## watch
wifi-watch = Afficher l’état maintenant et quand le Wi-Fi change de réseau
wifi-watch-help = Un signal qui devient seulement plus fort ou plus faible n’affiche rien.

## power
wifi-power = Afficher si le Wi-Fi est allumé, ou l’allumer ou l’éteindre
wifi-power-help = Sans STATE, l’état est affiché.
wifi-power-state = L’allumer ou l’éteindre, ou basculer entre les deux

## list
wifi-list = Lister les réseaux à portée et ceux enregistrés
wifi-list-help = Les réseaux à portée sont ceux captés récemment ; scan écoute à nouveau.
wifi-list-empty = Il n’y a aucun réseau.

## scan
wifi-scan = Chercher des réseaux et lister ceux à portée
wifi-scan-empty = Aucun réseau n’est à portée.

## connect
wifi-connect = Se connecter à un réseau
wifi-connect-help = Un réseau enregistré n’a pas besoin de phrase secrète ; celle qui est donnée remplace celle enregistrée. Un réseau qui se connecte avec un compte se rejoint d’abord depuis le menu réseau, puis par son nom.
wifi-connect-example-1 = rejoindre un réseau en demandant sa phrase secrète
wifi-connect-example-2 = rejoindre un réseau masqué avec la phrase secrète d’un fichier
wifi-connect-network = Le nom du réseau
wifi-connect-passphrase = La phrase secrète du réseau
wifi-connect-hidden = Chercher un réseau qui masque son nom
wifi-connect-security = Comment un réseau masqué est sécurisé, { $default } s’il a une phrase secrète

## disconnect
wifi-disconnect = Quitter le réseau, qui reste enregistré
wifi-disconnected = déconnecté

## forget
wifi-forget = Supprimer un réseau enregistré et sa phrase secrète
wifi-forget-network = Le nom d’un réseau enregistré
wifi-forget-confirm = Oublier le réseau { $name } et sa phrase secrète ?
wifi-forgot = { $name } oublié
