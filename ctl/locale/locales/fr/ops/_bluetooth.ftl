### lysctl bluetooth

bluetooth-summary = L’adaptateur Bluetooth et les appareils à proximité
bluetooth-connected = connecté
bluetooth-paired = associé
bluetooth-new = nouveau
bluetooth-scanning = recherche
bluetooth-label-battery = Batterie
bluetooth-label-trusted = Approuvé
bluetooth-label-signal = Signal
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Connectés
bluetooth-label-discoverable = Visible
bluetooth-label-scanning = Recherche
bluetooth-param-device = Le nom ou l’adresse d’un appareil, tels que list les affiche
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, qui ne donne pas son nom ({ $details })
bluetooth-identity-renamed = { $name }, qui se nomme lui-même { $itself } ({ $details })
bluetooth-error-no-device = aucun appareil ne s’appelle { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } appareils s’appellent { $name } ; désignez-en un par son adresse
    }
bluetooth-error-no-adapter = cet ordinateur n’a pas d’adaptateur Bluetooth
bluetooth-error-off = il est éteint ; bluetooth power l’allume
bluetooth-error-gone = l’appareil { $address } n’est plus là

## status
bluetooth-status = Afficher l’adaptateur et ce qui est connecté

## watch
bluetooth-watch = Afficher l’état maintenant et à chaque changement

## power
bluetooth-power = Afficher si le Bluetooth est allumé, ou l’allumer ou l’éteindre
bluetooth-power-help = Sans STATE, l’état est affiché.
bluetooth-power-state = L’allumer ou l’éteindre, ou basculer entre les deux

## discoverable
bluetooth-discoverable = Afficher ou définir si d’autres appareils peuvent trouver cet ordinateur
bluetooth-discoverable-help = Sans STATE, il est affiché. L’adaptateur le désactive de lui-même au bout d’un moment.
bluetooth-discoverable-state = Les laisser le trouver ou non, ou basculer entre les deux

## name
bluetooth-name = Afficher ou définir le nom que voient les autres appareils
bluetooth-name-help = Sans NAME, le nom est affiché.
bluetooth-name-name = Le nom à donner à cet ordinateur

## list
bluetooth-list = Lister les appareils et marquer ceux qui sont connectés
bluetooth-list-help = Les appareils sont ceux qui ont été associés et ceux entendus récemment ; scan en cherche d’autres.
bluetooth-list-empty = Il n’y a aucun appareil.

## scan
bluetooth-scan = Rechercher des appareils et les lister
bluetooth-scan-help = Un appareil ne se signale que lorsqu’il est allumé et prêt à être associé.
bluetooth-scan-for = Durée de la recherche, au plus { $longest }
bluetooth-scan-empty = Aucun appareil n’a été entendu.
bluetooth-error-scan-time = { $time } n’est pas une durée de recherche, qui est d’au plus { $longest }

## show
bluetooth-show = Afficher un appareil, sa batterie et son signal

## connect
bluetooth-connect = Connecter un appareil, en l’associant d’abord s’il est nouveau
bluetooth-connect-help = Le bureau demande le code quand l’association en exige un. Un appareil jamais associé doit être prêt à l’être et avoir été entendu par scan juste avant.
bluetooth-consent-connect = Connecter { $device } ? Il est associé, mais pas approuvé.
bluetooth-consent-pair = S’associer avec { $device } ? Il se connectera ensuite sans demander, et un clavier ou une souris contrôlera cet ordinateur.

## disconnect
bluetooth-disconnect = Déconnecter un appareil, qui reste associé

## forget
bluetooth-forget = Supprimer un appareil et son association
bluetooth-forget-help = Pour utiliser à nouveau l’appareil, il faut l’associer de nouveau.
bluetooth-forget-confirm = Oublier { $device } et son association ?
bluetooth-forgot = { $device } oublié

## trust
bluetooth-trust = Afficher ou définir si un appareil se connecte sans demander
bluetooth-trust-help = Sans STATE, il est affiché.
bluetooth-trust-state = L’approuver ou non, ou basculer entre les deux

## rename
bluetooth-rename = Donner à un appareil un nom de votre choix
bluetooth-rename-name = Le nom à lui donner
