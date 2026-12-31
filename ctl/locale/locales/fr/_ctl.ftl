### lysctl et lys-mcp : ce que dit chaque commande

ctl-summary = Piloter le bureau lys

## Help
ctl-title-usage = Utilisation :
ctl-title-arguments = Arguments
ctl-title-options = Options
ctl-title-commands = Commandes
ctl-title-examples = Exemples
ctl-title-more = Autres
ctl-title-exit-status = Code de sortie
ctl-area-shell = Shell
ctl-area-compositor = Compositeur
ctl-area-media = Médias et capture
ctl-area-system = Système
ctl-area-apps = Applications
ctl-option-json = Afficher le résultat en JSON, une surveillance sur une ligne par valeur
ctl-option-help = Montrer comment utiliser la commande
ctl-option-version = Afficher la version
ctl-option-yes = Le faire sans demander
ctl-command-help = Montrer comment utiliser une commande
ctl-command-completion = Afficher les complétions d’un shell
ctl-command-man = Afficher la page de manuel
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } ({ $default } si omis)
ctl-param-secret = { $help } ({ $stdin } le demande, ou lit l’entrée standard)
ctl-param-stdin = { $help } ({ $stdin } lit l’entrée standard)
ctl-exit-done = terminé
ctl-exit-failed = échec
ctl-exit-misused = la ligne de commande est incorrecte
ctl-exit-not-running = le service ne fonctionne pas
ctl-exit-refused = refusé ou annulé
ctl-exit-other-version = le service parle une autre version de son protocole
ctl-run-help = Lancez « { $command } » pour savoir comment l’utiliser.
ctl-version = { $program } version { $version }
ctl-man-section = Commandes utilisateur
ctl-man-name = Nom
ctl-man-synopsis = Synopsis
ctl-effect-read = Ne change rien.
ctl-effect-write = Change ce qui peut être rétabli.
ctl-effect-destructive = Ce qu’elle fait ne peut pas être annulé.
ctl-effect-undoes = La commande affichée l’annule.
ctl-effect-undoes-sometimes = Ce qu’elle fait ne peut pas être annulé, sauf si elle affiche la commande qui l’annule.
ctl-effect-confirms = Elle peut demander d’abord ; { $flag } répond oui.
ctl-content-help = Il est affiché octet par octet. En JSON, c’est du texte, ou des données base64 quand ce n’est pas du texte UTF-8.

## Questions
ctl-confirm-choices = [o/N]
ctl-confirm-yes-short = o
ctl-confirm-yes = oui
ctl-enter-secret = { $what } :
ctl-secret-value = la valeur

## Results
ctl-yes = oui
ctl-no = non

## Errors
ctl-cause = { $what } : { $detail }
ctl-error-operation = { $operation } : { $failure }
ctl-error-not-running = { $service } ne fonctionne pas
ctl-error-not-running-provided = { $service } ne fonctionne pas ({ $provider } le fournit)
ctl-error-timeout = { $service } n’a pas répondu à temps
ctl-error-missing = { $name } manque
ctl-error-no-parameter = il n’y a pas de paramètre { $name }
ctl-error-not-one-of = { $value } ne fait pas partie de { $values }
ctl-error-not-duration = { $value } n’est pas une durée comme 30s ou 5m
ctl-error-not-utf8 = ce n’est pas du texte UTF-8
ctl-error-not-boolean = { $value } n’est ni true ni false
ctl-error-not-number = { $value } n’est pas un nombre
ctl-error-not-natural = { $value } n’est pas un nombre entier de 0 à { $largest }
ctl-error-not-integer = { $value } n’est pas un nombre entier
ctl-error-not-array = { $name } : { $value } n’est pas un tableau
ctl-error-not-json-type = { $name } : { $value } n’est pas une valeur JSON de type { $type }
ctl-error-not-level = { $value } n’est ni un niveau de 0 à 100 ni un pas comme +5 ou -10
ctl-error-empty = c’est vide
ctl-error-no-path = "" n’est pas un chemin
ctl-error-find-file = trouver le fichier { $value }
ctl-error-unknown-account = compte inconnu : { $name }
ctl-error-unknown-folder = dossier inconnu : { $name }
ctl-error-unknown-app = application inconnue : { $name }
ctl-error-unknown-path = chemin inconnu : { $name }
ctl-error-unknown-launcher-row = ligne du lanceur inconnue : { $name }
ctl-error-write-json = écrire le résultat en JSON
ctl-error-write-result = écrire le résultat
ctl-error-nobody-to-ask = { $question } Personne n’est là pour répondre ; { $flag } répond oui
ctl-error-read-answer = lire la réponse
ctl-error-cancelled = annulé
ctl-error-secret-on-command-line = { $name } : un secret n’a pas sa place sur la ligne de commande ; donnez { $stdin } pour qu’il soit demandé, ou lu sur l’entrée standard
ctl-error-stdin-taken = { $name } : l’entrée standard a déjà été lue pour une autre valeur
ctl-error-read-stdin = { $name } : lire l’entrée standard
ctl-error-too-many = { $value } est un argument de trop
ctl-error-no-command = il n’y a pas de commande { $command }
ctl-error-no-command-near = il n’y a pas de commande { $command } ; vouliez-vous dire { $near } ?
ctl-error-flag-value = argument { $value } invalide pour l’option « { $flag } »
ctl-error-no-flag = option inconnue : { $flag }
ctl-error-flag-needs-value = l’option attend un argument : { $flag }
ctl-error-flag-syntax = syntaxe d’option incorrecte : { $flag }
ctl-error-shell = SHELL est l’un de { $shells }
ctl-error-write-completions = écrire les complétions de { $shell }
ctl-error-write-manual = écrire la page de manuel
ctl-error-read-terminal = lire les réglages du terminal
ctl-error-hide-typing = empêcher le terminal d’afficher ce qui est tapé
ctl-error-show-typing = faire à nouveau afficher au terminal ce qui est tapé
ctl-error-not-connected = ce programme n’est pas connecté au bus
ctl-error-close-bus = fermer la connexion au bus

## Services
ctl-service-compositor = le compositeur
ctl-service-shell = le shell

## What several nouns share
ctl-on = activé
ctl-off = désactivé
ctl-workspace-help = Un espace de travail est son numéro, le nom que lui donne une règle d’espace de travail, e+1 ou e-1 pour le suivant ou le précédent ouvert sur toutes les sorties, m+1 ou m-1 pour celui de la sortie active, vide pour le plus petit numéro libre, ou previous pour celui affiché auparavant.
ctl-toward-output = son nom, une direction depuis la sortie active, ou next
ctl-error-no-focused-output = aucune sortie n’a le focus
ctl-error-no-output-called = aucune sortie ne s’appelle { $name }
ctl-error-any-window = cela peut toucher n’importe quelle fenêtre, et une fenêtre hors d’atteinte est ouverte
ctl-error-no-app-called = aucune application ne s’appelle { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } applications s’appellent { $name } ; désignez-en une par son identifiant
    }
ctl-to-undo = pour annuler :
ctl-undo = Annuler une modification
ctl-undo-help = Une modification peut être annulée une fois, tant que { $program } tourne.
ctl-undo-change = Ce que la modification a affiché
ctl-edit-clear = Une partie à vider ; peut être répétée
ctl-error-edit-nothing = il n’y a rien à modifier : indiquez ce qui doit changer ou ce qu’il faut vider
ctl-error-edit-both = { $part } est à la fois donné et à vider
ctl-error-edit-empty = { $part } est donné sans rien : videz-le avec { $flag }
ctl-param-account = Le nom, l’adresse ou l’identifiant d’un compte
ctl-error-no-account-called = aucun compte ne s’appelle { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } comptes s’appellent { $name } ; désignez-en un par son identifiant
    }
ctl-error-connection-gone = la connexion { $uuid } n’existe plus

## Labels that many results have
ctl-label-name = Nom
ctl-label-state = État
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Sortie
ctl-label-app = Application
ctl-label-device = Périphérique
ctl-label-size = Taille
ctl-label-icon = Icône
ctl-label-kind = Type
ctl-label-address = Adresse
ctl-label-workspace = Espace de travail
ctl-label-volume = Volume
ctl-label-muted = Muet
ctl-label-used = Utilisé
ctl-label-title = Titre
ctl-label-profile = Profil
ctl-label-folder = Dossier
ctl-label-file = Fichier
ctl-label-path = Chemin
ctl-label-description = Description
ctl-label-account = Compte
ctl-label-layout = Disposition
ctl-label-type = Type
ctl-label-status = Statut
ctl-label-total = Total
ctl-label-available = Disponible
ctl-label-modified = Modifié
ctl-label-date = Date
ctl-label-automatic = Automatique
ctl-label-port = Port
ctl-label-error = Erreur
