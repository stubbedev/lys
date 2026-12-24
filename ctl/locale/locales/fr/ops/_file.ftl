### lysctl file

file-summary = La corbeille, les lecteurs, les emplacements réseau et la recherche de fichiers
file-service-drives = le service des lecteurs
file-location-help = Un emplacement est un chemin, ou par exemple sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ ou mtp://1-3/ pour ce qui se trouve ailleurs.
file-param-password = Le mot de passe du serveur, au lieu de celui que le gestionnaire de fichiers a gardé
file-param-file-or-folder = Un fichier ou un dossier
file-param-drive = Le nom d’un lecteur, son périphérique ou l’endroit où il est monté
file-label-drive = Lecteur
file-label-mounted-at = Monté sur
file-label-target = Cible
file-label-from = Provenance
file-label-trashed = Mis à la corbeille
file-transferred = { $count ->
    [one] { $count } fichier vers { $to }
   *[other] { $count } fichiers vers { $to }
}
file-skipped = { $count ->
    [one] { $count } ignoré
   *[other] { $count } ignorés
}
file-written = { $size } dans { $path }
file-deleted = { $count ->
    [one] { $count } fichier supprimé
   *[other] { $count } fichiers supprimés
}
file-error-no-location = { $value } n’est pas un emplacement
file-error-find = trouver { $value }
file-error-part = lire une partie à partir de 0 et d’au plus { $longest } octets
file-error-too-long = il en reste plus de { $longest } octets ; lisez une partie de cette longueur
file-error-is-folder = { $path } est un dossier
file-error-read = lire { $path }
file-error-not-regular = { $path } n’est pas un fichier avec un contenu propre
file-error-not-folder = { $path } n’est pas un dossier
file-error-no-home = il n’y a pas de dossier personnel
file-error-connect = se connecter à { $server }
file-error-auth = { $detail } ; donnez le mot de passe, ou laissez le gestionnaire de fichiers le garder
file-error-host-key = { $detail } ; connectez-vous d’abord avec le gestionnaire de fichiers pour lui faire confiance
file-error-certificate = { $detail } ; connectez-vous plutôt avec le gestionnaire de fichiers pour lui faire confiance
file-error-limit = la limite { $limit } n’est pas comprise entre 1 et { $longest }
file-error-no-drive = aucun lecteur ne s’appelle { $name }
file-error-several-drives = { $count ->
    [one] { $count } lecteurs s’appellent { $name } ; désignez-en un par son périphérique
   *[other] { $count } lecteurs s’appellent { $name } ; désignez-en un par son périphérique
}
file-error-encrypted = { $drive } est chiffré ; donnez sa phrase de passe
file-error-not-removable = { $drive } n’est pas un lecteur à débrancher ; file unmount le démonte
file-error-no-shell = le shell, qui accède à { $drive }, n’est pas en cours d’exécution
file-error-drive-gone = { $drive } n’est plus là
file-error-busy = { $detail } par { $holders }
file-error-no-trashed = aucun fichier de la corbeille ne s’appelle { $name }
file-error-several-trashed = { $count ->
    [one] { $count } fichiers de la corbeille s’appellent { $name } ; désignez-en un par son nom dans la corbeille
   *[other] { $count } fichiers de la corbeille s’appellent { $name } ; désignez-en un par son nom dans la corbeille
}
file-error-holds-unreachable = { $location } contient des fichiers hors d’atteinte
file-error-trash-unreachable = la corbeille contient des fichiers hors d’atteinte

## search
file-search = Trouver des fichiers d’après les mots de leur nom
file-search-help = La meilleure correspondance vient en premier, les fichiers utilisés récemment avant les autres. Les caches, les résultats de compilation et les autres lecteurs sont ignorés.
file-search-word = Une partie du nom, quelle que soit la casse
file-search-in = Le dossier où chercher, le dossier personnel sinon
file-search-limit = Le nombre maximal de fichiers à lister
file-search-hidden = Chercher aussi parmi les fichiers cachés
file-search-empty = Aucun fichier ne porte ce nom.
file-search-example-1 = trouver les noms qui contiennent les deux mots

## open
file-open = Ouvrir des fichiers ou des liens avec l’application qui leur correspond
file-open-help = app default indique de quelle application il s’agit, et app openers quelles autres existent.
file-open-target = Un fichier ou un lien
file-open-app = L’ID ou le nom de l’application à utiliser
file-open-example-1 = ouvrir une image avec une autre application

## reveal
file-reveal = Afficher des fichiers sélectionnés dans le gestionnaire de fichiers

## list
file-list = Lister un dossier, y compris sur un serveur ou un téléphone
file-list-help = ls fait de même pour un dossier de cet ordinateur. { file-location-help }
file-list-location = Le dossier à lister
file-list-empty = Le dossier est vide.
file-list-example-1 = lister un dossier sur un serveur
file-list-example-2 = se connecter avec le mot de passe contenu dans un fichier

## read
file-read = Afficher un fichier, y compris sur un serveur ou un téléphone
file-read-help = cat fait de même pour un fichier de cet ordinateur. { ctl-content-help } D’un fichier de plus de { $mebibytes } Mio, une partie est lue, désignée par un décalage et une longueur ; copy le prend en entier. { file-location-help }
file-read-location = Le fichier à lire
file-read-offset = Le nombre d’octets à sauter
file-read-length = Le nombre maximal d’octets à lire, tout ce qui reste sinon
file-read-example-1 = afficher un fichier sur un serveur
file-read-example-2 = afficher une partie d’un fichier

## write
file-write = Écrire un texte dans un fichier
file-write-help = Il remplace d’un coup tout ce que contenait le fichier : qui lit le fichier obtient l’ancien texte ou le nouveau. Les dossiers nécessaires sont créés.
file-write-text = Ce qu’il faut écrire
file-write-path = Le fichier à écrire
file-write-confirm = Écrire { $size } dans { $path }, à la place de ce qu’il contient ?
file-write-example-1 = écrire ce que contient un autre fichier

## copy and move
file-transfer-to = Le dossier où les mettre
file-transfer-existing = Que faire quand un nom est déjà pris
file-transfer-confirm = Remplacer ce qui porte le même nom dans { $to } ?
file-transfer-example-1 = envoyer un fichier sur un serveur
file-transfer-example-2 = récupérer les photos d’un téléphone
file-copy = Copier des fichiers vers ou depuis un serveur, un téléphone ou un lecteur
file-copy-help = cp fait de même entre deux dossiers de cet ordinateur. Rien de ce qui existe n’est écrasé, sauf s’il faut remplacer l’existant. { file-location-help }
file-move = Déplacer des fichiers vers ou depuis un serveur, un téléphone ou un lecteur
file-move-help = mv fait de même entre deux dossiers de cet ordinateur. Ce qui ne peut pas être renommé est copié en entier avant que l’original soit supprimé. Rien de ce qui existe n’est écrasé, sauf s’il faut remplacer l’existant. { file-location-help }

## trash
file-trash = Mettre des fichiers à la corbeille
file-trash-help = Chacun va dans la corbeille du lecteur où il se trouve, et restore le ramène.

## list-trash
file-list-trash = Lister le contenu de la corbeille de chaque lecteur
file-list-trash-empty = La corbeille est vide.

## restore
file-restore = Remettre des fichiers de la corbeille à leur place d’origine
file-restore-help = Rien de ce qui s’y trouve entre-temps n’est écrasé.
file-restore-file = Son nom dans la corbeille, tel que list-trash l’affiche, ou le chemin qu’il avait

## empty-trash
file-empty-trash = Supprimer définitivement tout le contenu de la corbeille
file-empty-trash-confirm = Supprimer définitivement tout le contenu de la corbeille ?

## list-drives
file-list-drives = Lister les lecteurs et les téléphones et marquer ceux qui sont montés
file-list-drives-empty = Aucun lecteur n’est branché.

## mount
file-mount = Monter un lecteur, en le déverrouillant s’il est chiffré
file-mount-passphrase = Ce qui déverrouille un lecteur chiffré
file-mount-example-1 = monter un lecteur par son nom
file-mount-example-2 = demander la phrase de passe et monter un lecteur chiffré

## unmount
file-unmount = Démonter un lecteur, qui reste branché

## eject
file-eject = Démonter un lecteur et l’éteindre, pour le débrancher

## watch
file-watch = Afficher chaque lecteur maintenant, puis quand il est branché, monté ou retiré
