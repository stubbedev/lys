### lysctl audio

audio-summary = Le volume, la sourdine, les périphériques audio et les applications qui jouent du son
audio-service = le service audio
audio-muted = muet
audio-unmuted = son actif
audio-none = aucun
audio-param-device = Le nom ou la description d’un périphérique, tels que list les affiche
audio-param-app = Le nom d’une application, ou son ID tel que apps l’affiche quand il y en a plusieurs
audio-param-input = L’entrée (microphone) au lieu de la sortie (haut-parleurs)
audio-label-card = Carte
audio-error-no-output = aucune sortie ne s’appelle { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } sorties s’appellent { $name } ; désignez-en une par son nom
    }
audio-error-no-input = aucune entrée ne s’appelle { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } entrées s’appellent { $name } ; désignez-en une par son nom
    }
audio-error-no-default-output = il n’y a pas de sortie par défaut
audio-error-no-default-input = il n’y a pas d’entrée par défaut
audio-error-no-app = aucune application ne s’appelle { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } applications s’appellent { $name } ; désignez-en une par son ID
    }
audio-error-no-card = aucune carte ne s’appelle { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } cartes s’appellent { $name } ; désignez-en une par son nom
    }
audio-error-device-and-app = désignez un périphérique ou une application, pas les deux

## status
audio-status = Afficher le périphérique utilisé, ou un autre, et son réglage

## volume
audio-volume = Afficher ou régler le volume
audio-volume-help = Sans LEVEL, le volume est affiché. La sourdine reste telle quelle.
audio-volume-level = Le niveau de 0 à 100, ou un pas comme +5 ou -10
audio-volume-example-1 = régler la sortie sur 50 %
audio-volume-example-2 = l’augmenter de 5 points
audio-volume-example-3 = baisser le microphone de 10 points
audio-volume-example-4 = régler le son de Firefox sur 30 %

## mute
audio-mute = Afficher ou régler la sourdine
audio-mute-help = Sans STATE, la sourdine est affichée.
audio-mute-state = Couper le son, le rétablir, ou basculer entre les deux
audio-mute-example-1 = couper le son de la sortie, ou le rétablir
audio-mute-example-2 = couper le microphone

## list
audio-list = Lister les périphériques et marquer celui utilisé
audio-list-empty = Il n’y a aucun périphérique.

## use
audio-use = Choisir le périphérique à utiliser
audio-use-example-1 = jouer le son sur ce périphérique

## watch
audio-watch = Afficher le périphérique utilisé et son volume, maintenant et à chaque changement

## apps
audio-apps = Lister les applications qui jouent ou enregistrent du son
audio-apps-empty = Aucune application n’utilise de périphérique.

## move
audio-move = Déplacer une application vers un autre périphérique
audio-move-example-1 = jouer le son de Firefox sur ce périphérique

## cards
audio-cards = Lister les cartes son et le profil de chacune
audio-cards-empty = Il n’y a aucune carte son.

## profile
audio-profile = Afficher ou régler le profil d’une carte son
audio-profile-help = Sans PROFILE, il est affiché. Les profils sont ceux que permet ce qui est branché.
audio-profile-card = Le nom ou la description d’une carte, tels que cards les affiche
audio-profile-profile = Le profil vers lequel basculer
