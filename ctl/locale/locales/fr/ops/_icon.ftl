### lysctl icon

icon-summary = Les icônes de la barre et des menus
icon-service = les icônes
icon-installed = installée
icon-import-by-hand = à importer à la main
icon-removed = supprimées
icon-opened = ouvert
icon-copied = { $count ->
    [one] icône dans { $directory }
   *[other] icônes dans { $directory }
}
icon-every-icon-there = Toutes les icônes que nomme la configuration sont installées.
icon-label-set = Jeu
icon-label-result = Résultat
icon-label-prefix = Préfixe
icon-label-has = Contenu
icon-label-site = Ses icônes
icon-label-installed-by = Installée par
icon-error-none-installed = aucune icône n’a été installée : { $failures }
icon-error-name-required = { $path } est un fichier seul, dont l’icône a besoin d’un nom

## list
icon-list = Lister les icônes installées
icon-list-help = Les icônes correspondant à QUERY viennent de la meilleure correspondance à la moins bonne.
icon-list-query = Seulement celles dont le nom correspond à ceci, comme dans le lanceur
icon-list-set = Seulement celles de ce jeu
icon-list-example-1 = trouver une icône pour éteindre
icon-list-example-2 = lister les icônes importées
icon-list-empty = Aucune icône de ce genre n’est installée.

## install
icon-install = Télécharger des icônes d’un jeu
icon-install-help = icon sets liste les jeux, avec les sites qui montrent leurs icônes.
icon-install-set = Le jeu d’où les télécharger
icon-install-slug = Le nom que le jeu donne à l’icône
icon-install-example-1 = installer tb-home-symbolic et tb-settings-symbolic

## import
icon-import = Installer des icônes à partir de vos propres fichiers SVG
icon-import-help = Une icône s’appelle cm-NAME-symbolic. Celles d’un répertoire prennent le nom de leurs fichiers et gardent le préfixe d’un jeu.
icon-import-path = Le fichier SVG, ou un répertoire qui en contient
icon-import-name = Le nom de l’icône d’un fichier seul
icon-import-example-1 = installer cm-logo-symbolic
icon-import-example-2 = installer toutes les icônes d’un répertoire
icon-import-empty = Il ne contient aucun fichier SVG.

## remove
icon-remove = Supprimer des icônes installées
icon-remove-help = Seulement celles de votre propre répertoire : ce que fournit lys reste.
icon-remove-name = L’icône, telle que list l’affiche
icon-remove-confirm = Supprimer { $icons } ?

## export
icon-export = Copier toutes les icônes installées dans un répertoire
icon-export-help = Sur une autre machine, icon import les y reprend.
icon-export-directory = Où les copier ; il est créé s’il n’existe pas

## setup
icon-setup = Installer les icônes fournies avec lys

## sets
icon-sets = Lister les jeux d’icônes depuis lesquels installer
icon-sets-empty = Il n’y a aucun jeu d’icônes.

## missing
icon-missing = Lister les icônes que nomme la configuration et que personne n’a installées

## sync
icon-sync = Installer les icônes que nomme la configuration et que personne n’a installées
icon-sync-help = Pour une configuration partagée entre plusieurs machines. Les icônes importées ne se téléchargent nulle part ; elles sont nommées.

## open
icon-open = Ouvrir le répertoire de vos icônes dans le gestionnaire de fichiers
