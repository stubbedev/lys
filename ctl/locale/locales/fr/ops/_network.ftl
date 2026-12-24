### lysctl network

network-summary = Comment l’ordinateur est connecté, et les connexions enregistrées
network-param-connection = Le nom ou l’UUID d’une connexion, tels que list les affiche
network-after-sign-in = après une connexion au portail
network-label-internet = Internet
network-label-over = Via
network-label-wired = Filaire
network-label-wifi = Wi-Fi
network-label-gateway = Passerelle
network-label-dns = DNS
network-error-no-connection = aucune connexion ne s’appelle { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } connexions s’appellent { $name } ; désignez-en une par son UUID
    }
network-error-no-radio = cet ordinateur n’a aucune radio à éteindre

## status
network-status = Afficher ce à quoi l’ordinateur est connecté

## airplane
network-airplane = Afficher si le mode avion est activé, ou l’activer ou le désactiver
network-airplane-help = Le mode avion éteint toutes les radios, dont le Wi-Fi et le Bluetooth. Sans STATE, il est affiché.
network-airplane-state = L’activer ou le désactiver, ou basculer entre les deux

## list
network-list = Lister les connexions enregistrées et marquer celles qui sont actives
network-list-empty = Aucune connexion n’est enregistrée.

## show
network-show = Afficher une connexion enregistrée

## connect
network-connect = Activer une connexion enregistrée
network-connect-help = Le bureau demande un mot de passe qui n’est pas enregistré. Un nouveau réseau Wi-Fi se rejoint avec wifi connect.

## disconnect
network-disconnect = Désactiver une connexion, qui reste enregistrée

## autoconnect
network-autoconnect = Afficher ou choisir si une connexion s’active d’elle-même
network-autoconnect-help = Sans STATE, c’est affiché.
network-autoconnect-state = La laisser s’activer d’elle-même ou non, ou basculer entre les deux

## proxy
network-proxy = Afficher ou choisir comment une connexion trouve son proxy
network-proxy-help = PROXY vaut { $none }, { $auto }, qui interroge le réseau, ou l’adresse d’un fichier PAC. Sans lui, le proxy est affiché. Un changement s’applique à la prochaine activation de la connexion.
network-proxy-proxy = Ce qu’il faut utiliser désormais
network-proxy-none = Se connecter directement
network-proxy-auto = Interroger le réseau

## forget
network-forget = Supprimer une connexion enregistrée et son mot de passe
network-forget-confirm = Oublier la connexion { $name } et son mot de passe ?
network-forgot = { $name } oubliée

## watch
network-watch = Afficher l’état maintenant et chaque fois qu’il change
