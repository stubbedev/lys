### lysctl window

window-summary = Les fenêtres : leur focus, leur place et leur affichage
window-param-window = L’ID de la fenêtre ; à défaut, celle qui a le focus
window-param-id = L’ID de la fenêtre
window-param-scratchpad = Le nom du scratchpad
window-param-workspace = L’espace de travail
window-state-unresponsive = ne répond pas
window-state-urgent = urgente
window-state-floating = flottante
window-state-fullscreen = plein écran
window-state-maximized = maximisée
window-state-pinned = épinglée
window-state-minimized = réduite
window-state-swallowed = avalée
window-label-position = Position
window-label-process = Processus
window-subject = fenêtre { $window } de { $app }, { $title }
window-error-no-window = aucune fenêtre { $window }
window-error-not-target = { $value } n’est ni l’ID d’une fenêtre ni une direction
window-state-help = Sans STATE, l’état est affiché.
window-state-state = Activer, désactiver ou basculer entre les deux
window-on-scrolling = Cela concerne un espace de travail défilant.

## list
window-list = Lister les fenêtres, les plus anciennes d’abord, et marquer celle qui a le focus
window-list-empty = Il n’y a aucune fenêtre.

## show
window-show = Afficher une fenêtre

## pick
window-pick = Attendre un clic sur une fenêtre et afficher son ID
window-pick-help = Échap annule.

## icon
window-icon = Afficher l’icône qu’une fenêtre s’est donnée, au format PNG
window-icon-example-1 = enregistrer l’icône de la fenêtre 7
window-icon-size = La taille de côté souhaitée en pixels : l’image la plus proche est affichée

## focus
window-focus = Donner le focus à une fenêtre
window-focus-help = Une fenêtre sur un autre espace de travail y est affichée, et une fenêtre réduite revient. Outre un ID, WINDOW peut être left, right, up ou down, last pour la fenêtre qui avait le focus avant, urgent pour une fenêtre qui demande l’attention, floating ou tiled pour les fenêtres de ce type sur l’espace de travail, ou parent et child pour le groupe autour de la fenêtre active et le retour.
window-focus-example-1 = donner le focus à la fenêtre 7
window-focus-example-2 = donner le focus à la fenêtre de gauche
window-focus-example-3 = revenir à la fenêtre qui avait le focus avant
window-focus-window = L’ID de la fenêtre, ou l’endroit où elle se trouve
window-focus-left = la fenêtre de gauche
window-focus-right = la fenêtre de droite
window-focus-up = la fenêtre au-dessus
window-focus-down = la fenêtre en dessous
window-focus-last = la fenêtre qui avait le focus avant
window-focus-urgent = la fenêtre qui demande l’attention
window-focus-floating = les fenêtres flottantes
window-focus-tiled = les fenêtres en mosaïque
window-focus-parent = le groupe autour de la fenêtre active
window-focus-child = redescendre depuis un groupe

## close
window-close = Demander à une fenêtre de se fermer

## minimize
window-minimize = Masquer une fenêtre avec ses boîtes de dialogue

## restore
window-restore = Faire revenir une fenêtre réduite et lui donner le focus
window-restore-window = L’ID de la fenêtre ; à défaut, la dernière réduite

## summon
window-summon = Amener ici la fenêtre d’une application et lui donner le focus, ou lancer l’application
window-summon-example-1 = amener un terminal sur cet espace de travail, ou en ouvrir un
window-summon-app = Une expression régulière sans espaces à laquelle correspond l’ID de l’application
window-summon-command = La commande shell à exécuter s’il n’y a pas de telle fenêtre

## float
window-float = Afficher ou définir si une fenêtre flotte

## fullscreen
window-fullscreen = Afficher ou définir si une fenêtre couvre sa sortie
window-fullscreen-example-1 = passer la fenêtre en plein écran, ou en sortir
window-fullscreen-example-2 = laisser un lecteur vidéo remplir sa tuile
window-fullscreen-fake = Laisser la fenêtre où elle est et lui dire seulement qu’elle est en plein écran

## maximize
window-maximize = Afficher ou définir si une fenêtre remplit la zone utilisable
window-maximize-help = { window-state-help } Une fenêtre maximisée laisse les barres visibles.

## pin
window-pin = Afficher ou définir si une fenêtre reste sur tous les espaces de travail
window-pin-help = { window-state-help } Une fenêtre en mosaïque devient d’abord flottante.

## swallow
window-swallow = Afficher ou définir si une fenêtre masque son terminal
window-swallow-help = { window-state-help } C’est activé pour une fenêtre affichée à la place du terminal depuis lequel elle a été lancée.

## move
window-move = Déplacer une fenêtre
window-move-help = Au bord de son espace de travail, la fenêtre passe sur la sortie voisine. Out la sort de son groupe.
window-move-way = Dans quelle direction, ou hors de son groupe

## swap
window-swap = Échanger une fenêtre avec sa voisine
window-swap-help = Chaque emplacement garde sa taille.
window-swap-direction = Dans quelle direction

## resize
window-resize = Agrandir ou rétrécir une fenêtre
window-resize-example-1 = l’élargir de 40 pixels et la réduire de 20 en hauteur
window-resize-width = Les pixels à ajouter à sa largeur
window-resize-height = Les pixels à ajouter à sa hauteur

## place
window-place = Faire flotter une fenêtre sur une partie de l’écran
window-place-help = Restore remet la fenêtre où elle était avant, flottante ou en mosaïque.
window-place-position = La partie de la zone utilisable

## move-to-workspace
window-move-to-workspace = Déplacer une fenêtre vers un espace de travail
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = envoyer la fenêtre sur l’espace de travail 3
window-move-to-workspace-example-2 = l’emmener sur un nouvel espace de travail
window-move-to-workspace-follow = Afficher cet espace de travail, avec le focus sur la fenêtre

## move-to-output
window-move-to-output = Déplacer une fenêtre vers une sortie et lui y donner le focus
window-move-to-output-output = La sortie : { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Déplacer une fenêtre dans un scratchpad

## group
window-group = Placer une fenêtre dans un nouveau groupe
window-group-layout = La façon dont le groupe dispose ses fenêtres
window-group-ephemeral = Dissoudre le groupe lorsqu’il ne reste qu’une fenêtre

## regroup
window-regroup = Changer la disposition du groupe d’une fenêtre
window-regroup-help = Toggle-tabs bascule entre les onglets et la division d’avant, opposite entre les deux divisions.
window-regroup-layout = La nouvelle disposition

## tab
window-tab = Afficher un onglet du groupe d’onglets le plus proche autour de la fenêtre active
window-tab-tab = Le numéro de l’onglet à partir de 1, next ou prev
window-tab-wrap = Reprendre à l’autre bout après le dernier onglet

## lock-tabs
window-lock-tabs = Empêcher les nouvelles fenêtres d’entrer dans le groupe d’onglets le plus proche autour d’une fenêtre
window-lock-tabs-state = Verrouiller le groupe, le déverrouiller ou basculer entre les deux

## equalize
window-equalize = Donner des parts égales aux fenêtres du groupe d’une fenêtre
window-equalize-all = Le faire pour chaque groupe de l’espace de travail

## consume
window-consume = Déplacer une fenêtre dans la colonne voisine
window-consume-help = { window-on-scrolling }
window-consume-side = Le côté où se trouve la colonne

## expel
window-expel = Sortir une fenêtre dans une colonne à elle
window-expel-help = { window-on-scrolling }

## center
window-center = Faire défiler la colonne d’une fenêtre jusqu’au milieu de la sortie
window-center-help = { window-on-scrolling }

## column-width
window-column-width = Définir la largeur de la colonne d’une fenêtre
window-column-width-help = WIDTH est une part de la sortie comme 50%, des pixels comme 800px, l’un ou l’autre précédé de + ou - pour la modifier d’autant, ou next et prev pour les préréglages de la configuration. { window-on-scrolling }
window-column-width-example-1 = occuper la moitié de la sortie
window-column-width-example-2 = en occuper un dixième de plus
window-column-width-example-3 = passer au préréglage suivant
window-column-width-width = La largeur, ou la modification

## column-layout
window-column-layout = Afficher les fenêtres de la colonne d’une fenêtre empilées ou en onglets
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = La façon de les afficher

## set
window-set = Donner à une fenêtre une règle propre jusqu’à sa fermeture
window-set-help = KEY et VALUE sont ceux d’une règle de fenêtre de la configuration de lys-wm, et l’emportent sur toutes les règles qui s’y trouvent.
window-set-example-1 = rendre la fenêtre 7 translucide
window-set-example-2 = lui donner une bordure rouge
window-set-key = La clé de la règle
window-set-value = Sa valeur, comme dans le fichier de configuration

## cast
window-cast = Montrer une fenêtre dans les diffusions d’écran dynamiques
window-cast-help = Une diffusion d’écran dynamique continue sans interruption lorsqu’elle est dirigée vers autre chose.
