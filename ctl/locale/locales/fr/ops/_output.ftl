### lysctl output

output-summary = Les sorties : leur focus, leur alimentation, leur lumière et ce qu’elles affichent
output-service-brightness = le service de luminosité
output-service-auto-brightness = la luminosité automatique
output-service-night-light = l’éclairage nocturne
output-empty = Il n’y a aucune sortie.
output-until-reload = Cela dure jusqu’à ce que lys-wm relise sa configuration.
output-when-enabled = Une sortie désactivée l’applique dès qu’elle est activée.
output-param-name = Le nom de la sortie
output-param-or-focused = Le nom de la sortie ; à défaut, celle qui a le focus
output-param-or-all = Le nom de la sortie ; à défaut, toutes
output-param-toward = La sortie : { ctl-toward-output }
output-label-mode = Mode
output-label-scale = Échelle
output-label-position = Position
output-label-rotation = Rotation
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Erreur de shader
output-label-frames = Images
output-is-primary = principale
output-mirrors = reproduit { $output }
output-disabled = désactivée
output-preferred = préféré
output-not-supported = non pris en charge
output-error-scale = { $value } n’est pas une échelle supérieure à 0
output-error-zoom = { $value } n’est ni in, ni out, ni reset, ni un facteur
output-error-not-dimmable = aucune sortie à luminosité réglable ne s’appelle { $name }
output-error-focus-unknown = on ne sait pas quelle sortie a le focus ; indiquez-en une

## list
output-list = Lister les sorties et marquer celle qui a le focus

## show
output-show = Afficher une sortie

## focus
output-focus = Donner le focus à une sortie et à la fenêtre active qui s’y trouve

## power
output-power = Allumer ou éteindre les sorties
output-power-help = Une sortie éteinte garde ses fenêtres, et seule cette commande la rallume.
output-power-state = Les allumer, les éteindre ou basculer vers l’autre état
output-power-example-1 = éteindre toutes les sorties
output-power-example-2 = en éteindre une, ou la rallumer

## modes
output-modes = Lister les modes que les sorties peuvent afficher et marquer les modes actuels
output-modes-help = Les sorties désactivées sont aussi listées.

## mode
output-mode = Définir la taille et la fréquence de rafraîchissement d’une sortie
output-mode-help = modes liste ce qu’une sortie peut afficher. { output-when-enabled } { output-until-reload }
output-mode-mode = Sa taille en pixels et, après un @, sa fréquence de rafraîchissement en hertz ; à défaut, la plus rapide
output-mode-example-1 = afficher cette taille à 144 hertz
output-mode-example-2 = afficher cette taille aussi vite que la sortie le peut

## scale
output-scale = Définir la taille à laquelle une sortie dessine
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = Combien de fois la taille de ses pixels, de 0.25 à 10
output-scale-example-1 = dessiner une fois et demie plus grand

## rotate
output-rotate = Faire pivoter ou retourner ce qu’affiche une sortie
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = De combien elle est pivotée dans le sens antihoraire, en degrés ; une sortie retournée, après sa symétrie gauche-droite
output-rotate-example-1 = l’afficher sur un moniteur posé sur la tranche

## enable
output-enable = Remettre une sortie désactivée dans la disposition

## disable
output-disable = Retirer une sortie de la disposition
output-disable-help = Ses espaces de travail passent sur une autre sortie, ce que power off ne fait pas. La dernière sortie qui affiche le bureau reste. { output-until-reload }

## primary
output-primary = Faire d’une sortie la sortie principale

## clear-primary
output-clear-primary = Ne laisser aucune sortie principale

## mirror
output-mirror = Faire afficher à une sortie ce qu’affiche une autre
output-mirror-shown = Le nom de la sortie qu’elle reproduit
output-mirror-example-1 = afficher l’écran du portable sur le projecteur

## unmirror
output-unmirror = Rendre ses propres espaces de travail à une sortie qui en reproduit une autre

## create
output-create = Ajouter une sortie virtuelle et afficher son nom
output-create-mode = Sa taille en pixels et, après un @, sa fréquence de rafraîchissement en hertz si elle n’est pas de 60
output-create-name = Son nom ; à défaut, lys-wm en choisit un
output-create-scale = Son échelle ; à défaut, celle de la configuration
output-create-example-1 = ajouter une sortie à partager ou à diffuser
output-create-example-2 = en ajouter une pour une tablette

## remove
output-remove = Supprimer une sortie virtuelle
output-remove-help = Ses espaces de travail passent sur une autre sortie, comme lorsqu’on débranche un câble.

## zoom
output-zoom = Agrandir la sortie sous le pointeur
output-zoom-to = in, out, reset ou un facteur de 1 à 16
output-zoom-example-1 = agrandir de moitié en plus, autour du pointeur
output-zoom-example-2 = agrandir trois fois
output-zoom-example-3 = tout afficher de nouveau

## cast
output-cast = Afficher une sortie dans les partages d’écran dynamiques
output-cast-help = Un partage d’écran dynamique continue sans interruption lorsqu’il est dirigé vers autre chose.

## frames
output-frames = Compter les images affichées par chaque sortie

## brightness
output-brightness = Afficher ou définir la luminosité d’une sortie
output-brightness-help = Sans LEVEL, la luminosité est affichée. Un changement s’arrête au niveau le plus bas que permet la configuration de lys-shell, et le niveau atteint est affiché.
output-brightness-level = Le niveau de 0 à 100, ou un pas comme +5 ou -10
output-brightness-example-1 = régler la sortie active sur 50%
output-brightness-example-2 = l’augmenter de 10 points
output-brightness-example-3 = en baisser une autre de 10 points

## resume-auto-brightness
output-resume-auto-brightness = Laisser de nouveau la lumière de la pièce régler la luminosité
output-resume-auto-brightness-help = La luminosité automatique se met en pause quand la luminosité est modifiée à la main.

## night-light
output-night-light = Afficher ou définir si les sorties affichent des couleurs plus chaudes la nuit
output-night-light-help = Sans STATE, l’état est affiché, avec la température de couleur s’il est activé. Un horaire l’active ou le désactive de nouveau à son prochain changement.
output-night-light-state = L’activer, le désactiver ou basculer entre les deux
output-night-light-example-1 = l’activer, ou le désactiver s’il est activé

## preview-night-light
output-preview-night-light = { $seconds ->
    [one] Afficher une température de couleur pendant { $seconds } seconde
   *[other] Afficher une température de couleur pendant { $seconds } secondes
}
output-preview-night-light-help = Ensuite, les sorties affichent ce qu’elles affichaient avant, l’éclairage nocturne s’il est activé.
output-preview-night-light-kelvin = La température de couleur, de { $warmest }, la plus chaude, à { $coolest }
output-preview-night-light-example-1 = voir à quel point 3000 kelvins sont chauds
