### lysctl vpn

vpn-summary = Les VPN enregistrés, et leur activation et désactivation
vpn-service = le service VPN
vpn-param-vpn = Le nom ou l’UUID d’un VPN, tels que list les affiche
vpn-label-vpn = VPN
vpn-error-no-vpn = aucun VPN ne s’appelle { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } VPN s’appellent { $name } ; désignez-en un par son UUID
    }

## status
vpn-status = Afficher si un VPN est actif, et lequel

## list
vpn-list = Lister les VPN enregistrés et marquer ceux qui sont actifs
vpn-list-empty = Aucun VPN n’est enregistré.

## show
vpn-show = Afficher un VPN enregistré

## connect
vpn-connect = Activer un VPN enregistré
vpn-connect-help = Le bureau demande un mot de passe qui n’est pas enregistré. Une connexion dans le navigateur est attendue.

## disconnect
vpn-disconnect = Désactiver un VPN, qui reste enregistré

## complete-sign-in
vpn-complete-sign-in = Transmettre la réponse du navigateur à la connexion VPN qui l’attend
vpn-complete-sign-in-help = Le bureau exécute ceci quand un navigateur est envoyé vers une adresse globalprotectcallback: à la fin d’une connexion.
vpn-complete-sign-in-uri = L’adresse vers laquelle le navigateur a été envoyé

## watch
vpn-watch = Afficher l’état maintenant et chaque fois qu’il change
