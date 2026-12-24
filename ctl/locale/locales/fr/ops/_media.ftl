### lysctl media

media-summary = Les lecteurs multimédias, et ce qu’ils lisent
media-service = le service multimédia
media-param-player = L’ID ou le nom d’un lecteur, tel que list l’affiche, au lieu du lecteur actif
media-no-player = aucun lecteur
media-label-player = Lecteur
media-label-artist = Artiste
media-label-album = Album
media-label-length = Durée
media-label-loop = Répétition
media-label-shuffle = Aléatoire
media-error-no-player = aucun lecteur ne s’appelle { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } lecteurs s’appellent { $name } ; désignez-en un par son ID
    }
media-error-not-position = { $value } n’est ni une position comme 90 ou 1m30s, ni un pas comme +10 ou -10
media-error-no-shuffle = { $player } n’a pas de lecture aléatoire
media-error-no-loop = { $player } n’a pas de mode de répétition
media-error-no-lyrics = lrclib.net n’a pas les paroles de { $title } par { $artist }

## list
media-list = Lister les lecteurs et marquer le lecteur actif
media-list-empty = Il n’y a aucun lecteur.

## status
media-status = Montrer un lecteur et ce qu’il lit

## play, pause, toggle, stop, next, previous
media-play = Lancer ou reprendre la lecture
media-pause = Mettre en pause
media-toggle = Mettre en pause un lecteur qui joue, et lancer celui qui ne joue pas
media-stop = Arrêter la lecture
media-next = Passer au morceau suivant
media-previous = Revenir au morceau précédent

## position
media-position = Afficher ou définir où en est un lecteur dans son morceau
media-position-help = Sans POSITION, elle est affichée, avec la durée du morceau si le lecteur l’indique. Un pas s’arrête au début et à la fin du morceau.
media-position-position = La position, comme 90 ou 1m30s, ou un pas comme +10 ou -10 ; un nombre seul est en secondes
media-position-example-1 = aller à une minute et demie du morceau
media-position-example-2 = avancer de 10 secondes
media-position-example-3 = reculer de 10 secondes

## shuffle
media-shuffle = Afficher ou définir si les morceaux sont lus dans un ordre aléatoire
media-shuffle-help = Sans STATE, il est affiché.
media-shuffle-state = L’activer, le désactiver ou basculer entre les deux
media-shuffle-example-1 = l’activer, ou le désactiver s’il est actif

## loop
media-loop = Afficher ou définir ce que répète un lecteur
media-loop-help = Sans MODE, il est affiché.
media-loop-mode = Ne rien répéter, répéter le morceau ou la liste de lecture
media-loop-example-1 = répéter le morceau

## use
media-use = Choisir le lecteur actif
media-use-help = Le lecteur actif est celui sur lequel agissent les touches multimédias et toute opération qui ne nomme aucun lecteur.
media-use-player = L’ID ou le nom d’un lecteur, tel que list l’affiche
media-use-example-1 = faire de Spotify le lecteur actif

## lyrics
media-lyrics = Afficher les paroles du morceau en cours
media-lyrics-help = Elles viennent de lrclib.net, interrogé avec le titre, l’artiste, l’album et la durée du morceau.

## watch
media-watch = Afficher ce qui est lu maintenant, puis à chaque changement
media-watch-help = La durée du morceau est omise, car celle d’un flux en direct augmente sans cesse ; status l’indique. Tant que le lecteur n’est pas là, « { media-no-player } » est affiché, et la surveillance continue.
