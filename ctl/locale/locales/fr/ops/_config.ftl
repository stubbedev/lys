### lysctl config

config-summary = Les paramètres du bureau
config-service = la configuration
config-param-path = Le paramètre ou la section
config-label-setting = Paramètre
config-label-value = Valeur
config-label-set-by = Défini par
config-label-section = Section
config-label-what-it-is = Description
config-not-overridden = non remplacé
config-dropped = abandonné
config-every-override = Tous les remplacements
config-error-no-section = aucune section ne s’appelle { $name }
config-error-not-set = { $path } n’est pas défini
config-error-no-default = { $path } n’a pas de valeur par défaut

## list
config-list = Lister les paramètres avec leur valeur et leur origine
config-list-help = Un paramètre est tel que le bureau le fournit ({ $default }), défini par le fichier de configuration ({ $config }) ou remplacé par-dessus ({ $runtime }). Les clés d’API et les valeurs d’en-tête d’un fournisseur d’IA sont masquées.
config-list-under = Seulement les paramètres de cette section
config-list-empty = Aucun paramètre de ce type.

## get
config-get = Afficher la valeur d’un paramètre ou d’une section entière
config-get-help = Ce qu’il affiche, config set le reprend tel quel.
config-get-example-1 = afficher où se trouve la barre
config-get-example-2 = afficher tous les paramètres de l’horloge

## set
config-set = Remplacer un paramètre par-dessus le fichier de configuration
config-set-help = Un paramètre qui contient du texte prend la valeur telle quelle, tout autre la lit comme du YAML. Un shell en cours d’exécution suit aussitôt.
config-set-value = La valeur, telle que get l’affiche
config-set-example-1 = déplacer la barre
config-set-example-2 = définir la section que contient l’entrée standard

## reset
config-reset = Abandonner le remplacement d’un paramètre
config-reset-help = Ce que dit le fichier de configuration s’applique de nouveau, sinon la valeur par défaut.
config-reset-path = Le paramètre

## reset-all
config-reset-all = Abandonner tous les remplacements
config-reset-all-help = Le fichier de configuration reste tel quel.
config-reset-all-confirm = Abandonner tous les paramètres modifiés en dehors du fichier de configuration ?

## sections
config-sections = Lister les sections dans lesquelles se trouvent les paramètres
config-sections-empty = Il n’y a aucune section.

## default
config-default = Afficher la valeur d’un paramètre tant qu’il n’est pas défini
config-default-help = Sans PATH, ce sont tous les paramètres, sous forme d’un fichier de configuration qui ne change rien.
config-default-example-1 = afficher où se trouve la barre tant qu’elle n’est pas déplacée
config-default-example-2 = conserver tous les paramètres avec leur valeur par défaut dans un fichier

## schema
config-schema = Afficher le schéma JSON du fichier de configuration
config-schema-help = Un éditeur s’en sert pour vérifier et compléter le fichier. Le shell en garde une copie à côté du fichier, sous le nom schema.json.
