### lysctl idle

idle-summary = Garder le bureau éveillé quand personne ne l’utilise
idle-service = l’inhibition de veille
idle-forever = sans fin
idle-until-off = jusqu’à ce qu’il soit désactivé
idle-param-duration = Combien de temps, par exemple 90, 30m, 1h30m ou { $forever } ; à défaut, la durée enregistrée. Un nombre seul compte en minutes
idle-label-kept-awake = Gardé éveillé
idle-label-ends = Fin
idle-label-remaining = Restant
idle-label-duration = Durée
idle-label-apps = Applications
idle-label-reason = Raison
idle-error-length = { $value } n’est ni une durée comme 90, 30m ou 1h30m, ni { $forever }

## status
idle-status = Afficher si le bureau est gardé éveillé, pour combien de temps et par quelles applications

## on
idle-on = Garder le bureau éveillé
idle-on-help = Les écrans ne baissent pas, la session ne se verrouille pas et la machine ne se met pas en veille faute d’utilisation. S’il est déjà activé, le décompte repart de zéro.
idle-on-example-1 = le garder éveillé pendant une heure et demie
idle-on-example-2 = le garder éveillé jusqu’à ce qu’il soit désactivé

## off
idle-off = Ne plus garder le bureau éveillé
idle-off-help = Une application qui le garde éveillé continue de le faire.

## toggle
idle-toggle = Garder le bureau éveillé, ou arrêter s’il l’est déjà

## duration
idle-duration = Afficher ou définir combien de temps le bureau est gardé éveillé par défaut
idle-duration-help = Sans DURATION, elle est affichée. La modifier pendant que le bureau est gardé éveillé fait repartir le décompte.
idle-duration-duration = La nouvelle durée, par exemple 90, 30m, 1h30m ou { $forever } ; un nombre seul compte en minutes
idle-duration-example-1 = le garder éveillé 45 minutes désormais

## holds
idle-holds = Lister les applications qui gardent le bureau éveillé, et pourquoi
idle-holds-empty = Aucune application ne garde le bureau éveillé.

## watch
idle-watch = Afficher ce qui garde le bureau éveillé maintenant, puis à chaque changement
