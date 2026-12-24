### lysctl workspace

workspace-summary = Les espaces de travail et les scratchpads, et la disposition de leurs fenêtres
workspace-label-windows = Fenêtres
workspace-label-visible = Visible
workspace-label-tiled = En mosaïque
workspace-label-floating = Flottantes
workspace-label-scratchpad = Scratchpad
workspace-error-no-window = aucune fenêtre { $window }
workspace-error-not-layout = ce n’est pas le JSON d’une disposition

## list
workspace-list = Lister les espaces de travail ouverts et marquer celui qui a le focus
workspace-list-empty = Il n’y a aucun espace de travail.

## focus
workspace-focus = Afficher un espace de travail et lui donner le focus
workspace-focus-help = { ctl-workspace-help }
workspace-focus-workspace = L’espace de travail
workspace-focus-example-1 = aller à l’espace de travail 3
workspace-focus-example-2 = revenir au précédent

## move-to-output
workspace-move-to-output = Déplacer l’espace de travail actif et ses fenêtres vers une sortie
workspace-move-to-output-output = La sortie : { ctl-toward-output }

## swap
workspace-swap = Échanger les espaces de travail affichés par deux sorties
workspace-swap-first = Une sortie : { ctl-toward-output }
workspace-swap-second = L’autre sortie : { ctl-toward-output }

## arrange
workspace-arrange = Disposer l’espace de travail actif en arbre ou en bande de colonnes
workspace-arrange-help = Un arbre se compose de divisions et de groupes d’onglets. Une bande défile latéralement, et chaque fenêtre non imbriquée en devient une colonne.
workspace-arrange-as = La façon de disposer les fenêtres

## layouts
workspace-layouts = Lister la disposition des fenêtres de chaque espace de travail
workspace-layouts-help = En JSON, chaque disposition est de la forme qu’accepte set-layout.
workspace-layouts-empty = Aucun espace de travail ne contient de fenêtre.

## set-layout
workspace-set-layout = Construire la disposition d’un espace de travail
workspace-set-layout-help = Les fenêtres que nomme la disposition passent sur son espace de travail, son arbre est reconstruit et ses fenêtres flottantes prennent leur place.
workspace-set-layout-layout = Le JSON d’une disposition, comme dans celui de layouts

## scratchpads
workspace-scratchpads = Lister les scratchpads et marquer ceux qui sont affichés
workspace-scratchpads-empty = Il n’y a aucun scratchpad.

## scratchpad
workspace-scratchpad = Afficher un scratchpad sur la sortie active, ou l’y masquer
workspace-scratchpad-scratchpad = Le nom du scratchpad

## hide-scratchpad
workspace-hide-scratchpad = Masquer le scratchpad affiché sur la sortie active
