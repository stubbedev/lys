### lysctl input

input-summary = Les périphériques d’entrée, la disposition du clavier et les touches de verrouillage
input-label-number = Numéro
input-label-caps-lock = Verr. Maj
input-label-num-lock = Verr. Num
input-label-scroll-lock = Arrêt défil.
input-error-no-active-layout = le clavier n’a aucune disposition active
input-error-no-layout = aucune disposition ne s’appelle { $name }
input-error-several-layouts =
    { $count ->
       *[other] { $count } dispositions s’appellent { $name } ; désignez-en une par son numéro
    }
input-error-delay = { $value } n’est ni { $off } ni une durée de 0ms à { $longest }ms

## list
input-list = Lister les périphériques d’entrée
input-list-empty = Il n’y a aucun périphérique d’entrée.

## layouts
input-layouts = Lister les dispositions du clavier et marquer celle qui est active
input-layouts-empty = Le clavier n’a aucune disposition.

## layout
input-layout = Afficher ou choisir la disposition du clavier
input-layout-layout = Le numéro ou le nom d’une disposition, tels que layouts les liste, ou { $next }
input-layout-example-1 = passer à la disposition suivante, et de la dernière à la première
input-layout-example-2 = taper avec la disposition danoise

## locks
input-locks = Indiquer quelles touches de verrouillage sont actives

## sticky-keys
input-sticky-keys = Maintenir pour la touche suivante un modificateur pressé seul
input-sticky-keys-help = Pressé deux fois, le modificateur reste actif jusqu’à ce qu’il soit pressé de nouveau.
input-sticky-keys-state = L’activer ou le désactiver

## slow-keys
input-slow-keys = N’accepter une touche qu’après l’avoir tenue un moment
input-slow-keys-delay = Combien de temps tenir une touche, ou { $off }
input-slow-keys-example-1 = ignorer les touches à peine effleurées
input-slow-keys-example-2 = accepter chaque touche aussitôt
