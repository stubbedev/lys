### lysctl contact

contact-summary = Les contacts et leurs carnets d’adresses
contact-service = le service des contacts
contact-param-contact = Le nom, une adresse ou l’identifiant d’un contact
contact-label-name = Nom
contact-label-email = Courriel
contact-label-phone = Téléphone
contact-label-organization = Organisation
contact-label-title = Fonction
contact-label-link = Lien
contact-label-address = Adresse
contact-label-birthday = Anniversaire
contact-label-note = Note
contact-label-date = Date
contact-label-occasion = Occasion
contact-label-years = Ans
contact-label-book = Carnet
contact-label-from = Conservé dans
contact-error-none-called = aucun contact ne s’appelle { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } contacts s’appellent { $name } ; désignez-en un par une adresse ou son identifiant
    }
contact-error-no-book = aucun carnet d’adresses ne s’appelle { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } carnets d’adresses s’appellent { $name } ; désignez-en un par son identifiant
    }
contact-error-no-usual = il n’y a pas de carnet pour un nouveau contact ; indiquez-en un
contact-error-not-day = { $value } n’est pas un jour comme 1990-03-31, ou --03-31 sans son année

## list
contact-list = Lister les contacts
contact-list-help = Les fiches d’une même personne dans plusieurs carnets sont un seul contact.
contact-list-empty = Il n’y a pas de contacts.

## search
contact-search = Trouver des contacts par tout ce que disent leurs fiches
contact-search-help = Les mots sont trouvés par leur début, les initiales et les parties d’un numéro aussi, sans accents. Ceux à qui l’on écrit le plus viennent d’abord.
contact-search-words = Les mots à chercher
contact-search-empty = Aucun contact n’a ces mots.

## show
contact-show = Afficher un contact en entier

## birthdays
contact-birthdays = Lister les anniversaires, le prochain d’abord
contact-birthdays-empty = Aucun contact n’a d’anniversaire.

## new
contact-new = Ajouter un contact
contact-new-example = ajouter un contact avec une adresse et un anniversaire
contact-new-name = Comment s’appelle le contact
contact-new-email = Une adresse où écrire, qui peut être répétée
contact-new-phone = Un numéro à appeler, qui peut être répété
contact-new-organization = Où travaille le contact
contact-new-birthday = L’anniversaire, comme 1990-03-31, ou --03-31 sans son année
contact-new-note = Une note sur le contact
contact-new-book = Le carnet où ajouter, l’habituel si rien n’est indiqué

## delete
contact-delete = Supprimer un contact
contact-delete-help = Toutes les fiches du contact sont supprimées, sur le serveur d’un compte aussi. La commande qui les ramène est affichée.
contact-delete-confirm = Supprimer { $name } ?
contact-deleted = Supprimé ; pour annuler :

## undo
contact-undo = Annuler une modification
contact-undo-help = Une modification peut être annulée une fois, tant que lys-contacts tourne.
contact-undo-change = Ce que la modification a affiché

## import
contact-import = Ajouter les contacts d’un fichier .vcf
contact-import-help = Celui qui existe déjà devient tel que le fichier l’a.
contact-import-file = Le fichier .vcf
contact-imported =
    { $count ->
        [one] { $count } contact ajouté ; pour annuler :
       *[other] { $count } contacts ajoutés ; pour annuler :
    }

## export
contact-export = Écrire des contacts dans un fichier .vcf
contact-export-file = Le fichier à écrire
contact-export-contacts = Les contacts à écrire, tous si rien n’est indiqué
contact-exported =
    { $count ->
        [one] { $count } contact écrit
       *[other] { $count } contacts écrits
    }

## books
contact-books = Lister les carnets d’adresses
contact-books-help = Un carnet est conservé par lys-contacts seul, dans un dossier de fichiers .vcf ou sur le serveur d’un compte.

## sync
contact-sync = Synchroniser les carnets d’adresses maintenant
