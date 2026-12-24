launcher-section-positions = Positions de fenêtre
launcher-position-left-half = Moitié gauche
launcher-position-right-half = Moitié droite
launcher-position-top-half = Moitié haute
launcher-position-bottom-half = Moitié basse
launcher-position-top-left-quarter = Quart haut gauche
launcher-position-top-right-quarter = Quart haut droit
launcher-position-bottom-left-quarter = Quart bas gauche
launcher-position-bottom-right-quarter = Quart bas droit
launcher-position-left-third = Tiers gauche
launcher-position-center-third = Tiers central
launcher-position-right-third = Tiers droit
launcher-position-left-two-thirds = Deux tiers gauches
launcher-position-right-two-thirds = Deux tiers droits
launcher-position-center = Centrer
launcher-position-almost-maximize = Presque maximiser
launcher-position-maximize = Maximiser
launcher-position-next-display = Écran suivant
launcher-position-restore = Rétablir la position
launcher-position-keywords = fenêtre position déplacer aimanter moitié tiers quart
launcher-position-subtitle = Fenêtre active
launcher-position-no-window = Aucune fenêtre n’a le focus
launcher-action-move-window = Déplacer la fenêtre
launcher-layout-save = Enregistrer la disposition
launcher-layout-restore = Restaurer la disposition
launcher-layout-save-subtitle = Les espaces de travail, leurs fenêtres et applications
launcher-layout-restore-subtitle = Ouvrir et disposer les espaces de travail enregistrés
launcher-layout-keywords = fenêtre disposition espaces enregistrer restaurer disposer applications
launcher-layout-nothing-to-save = Aucune fenêtre avec une application à enregistrer
launcher-layout-saved = { $windows ->
    [one] { $windows } fenêtre enregistrée
   *[other] { $windows } fenêtres enregistrées
} sur { $workspaces ->
    [one] { $workspaces } espace de travail
   *[other] { $workspaces } espaces de travail
}
launcher-layout-unnamed = { $windows ->
    [one] { $windows } fenêtre sans application ignorée
   *[other] { $windows } fenêtres sans application ignorées
}
launcher-layout-none = Aucune disposition enregistrée
launcher-layout-unreadable = La disposition enregistrée est illisible
launcher-layout-no-output = Aucun écran où restaurer la disposition
launcher-layout-wm-gone = lys-wm s’est arrêté pendant la restauration
launcher-layout-placed = { $windows ->
    [one] { $windows } fenêtre placée
   *[other] { $windows } fenêtres placées
}
launcher-layout-launched = Ouvert : { $apps }
launcher-layout-moved = { $workspaces ->
    [one] { $workspaces } espace de travail
   *[other] { $workspaces } espaces de travail
} de { $from } déplacés vers { $to }
launcher-layout-app-not-installed = { $app } n’est pas installée
launcher-layout-app-late = { $app } n’a pas ouvert { $windows ->
    [one] { $windows } fenêtre
   *[other] { $windows } fenêtres
} à temps
launcher-layout-app-left-out = { $windows ->
    [one] { $windows } fenêtre
   *[other] { $windows } fenêtres
} de { $app } non restaurées
launcher-layout-workspace-refused = Espace de travail { $workspace } non disposé
