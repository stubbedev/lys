agents-title = Agents
agents-sessions = Projets et sessions
agents-untitled = Nouvelle session
agents-works = Au travail
agents-waits = Vous attend
agents-failed = Échec
agents-finished = Terminé
agents-new = Nouvelle session
agents-new-in = Nouvelle session dans { $project }
agents-open-project = Ouvrir un projet…
agents-choose-project = Choisissez le dossier d’un projet
agents-search = Rechercher des sessions
agents-first = Commencer la première session
agents-more = Afficher plus
agents-nothing-found = Aucun résultat
agents-nothing-found-detail = Aucune session n’a ces mots dans son titre.
agents-no-project-open = Ouvrez un projet
agents-no-project-open-detail = Un projet est un dossier dans lequel travaillent les agents. Ses sessions apparaissent ici.
agents-none-open = Aucune session ouverte
agents-none-open-detail = Choisissez-en une, ou appuyez sur { $key } pour en commencer une.
agents-lost = Le service des agents ne répond pas. Une nouvelle tentative est en cours.
agents-read-failed = Les sessions n’ont pas pu être lues
agents-find-failed = Cette session n’existe pas
agents-begin-failed = La session n’a pas pu commencer
agents-no-project = Ce n’est pas un dossier
agents-open-failed = Le projet n’a pas pu être ouvert
agents-try-again = Réessayer
agents-undo = Annuler
agents-cancel = Annuler
agents-close = Fermer
agents-open = Ouvrir
agents-shortcuts = Raccourcis clavier
agents-keys-sessions = Sessions
agents-keys-window = Fenêtre
agents-next-session = Session suivante
agents-previous-session = Session précédente
agents-sidebar-toggle = Afficher ou masquer la barre latérale
agents-sidebar-show = Afficher la barre latérale
agents-sidebar-hide = Masquer la barre latérale
agents-sidebar-close = Fermer la barre latérale
agents-sidebar-width = Largeur de la barre latérale
agents-next-pane = Volet suivant
agents-copy-code = Copier le code
agents-copy-failed = La copie a échoué
agents-earlier = Afficher ce qui précède
agents-earlier-failed = Impossible de lire ce qui précède
agents-thinking = Réfléchit…
agents-thought = A réfléchi
agents-thought-for = A réfléchi pendant { $time }
agents-retrying = Le modèle n’a pas répondu ({ $why }). Nouvel essai.
agents-folding = Résume le début de la session pour faire de la place
agents-stopped = Arrêté
agents-stopped-length = La réponse est coupée ici : elle a atteint la longueur maximale.
agents-stopped-declined = Le modèle a refusé de continuer.
agents-stopped-interrupted = Interrompu ici, car le service s’est arrêté.
agents-peer-said = De la session « { $session } »
agents-picture = Image
agents-file = Fichier { $name }
agents-call-runs = en cours
agents-call-never = non exécuté
agents-call-denied = refusé
agents-call-cancelled = arrêté
agents-call-unknown = résultat inconnu
agents-call-exit = code de sortie { $status }
agents-call-empty = Il n’y a rien de plus.
agents-ran-by-user = lancé par vous
agents-hook-refused = Le hook { $hook } l’a refusé : { $text }
agents-hook-halted = Le hook { $hook } a mis fin au travail : { $text }
agents-hook-told = Le hook { $hook } dit : { $text }
agents-hook-failed = Le hook { $hook } a échoué : { $text }
agents-conversation = Conversation
agents-rename = Renommer
agents-renamed = Renommée en « { $session } »
agents-delete = Supprimer
agents-deleted = « { $session } » supprimée
agents-redo = Rétablir
agents-undo-failed = Cela n’a pas pu être annulé
agents-change-failed = Cela n’a pas pu être modifié
agents-keys-write = Écriture
agents-field = Message
agents-send = Envoyer
agents-new-line = Nouvelle ligne
agents-stop = Arrêter
agents-stop-failed = L’arrêt n’a pas abouti
agents-send-failed = Cela n’a pas été envoyé : { $why }
agents-no-model = Aucun modèle n’est configuré. Ajoutez un fournisseur d’IA dans les paramètres.
agents-model = Modèle
agents-queued = Attend que le modèle y arrive
agents-queued-still = N’a pas été envoyé avant la fin du service
agents-queued-from = De « { $session } » : { $text }
agents-go-on = Continuer
agents-take-back = Reprendre
agents-take-back-failed = Cela n’a pas pu être repris
agents-add-files = Ajouter des fichiers
agents-remove-file = Retirer { $name }
agents-too-many-files = Un message emporte au plus { $count } fichiers.
agents-file-unread = Un fichier n’a pas pu être lu.
agents-offered = Commandes et fichiers
agents-offers-failed = Ce qui peut être mis ici n’a pas pu être lu.
agents-to-ask = Aller à ce qui est demandé
agents-more-asked = { $count ->
    [one] Une autre question attend ensuite
   *[other] { $count } autres questions attendent ensuite
}
agents-asked-by = L’agent « { $agent } » le demande.
agents-asked-for = La session « { $session } » l’a voulu, pas vous.
agents-ask-run = Exécuter cette commande ?
agents-ask-folder = Dans le dossier { $folder }
agents-ask-change = Modifier { $path } ?
agents-ask-do = Autoriser ceci ?
agents-ask-questions = Quelques questions
agents-ask-password = Un programme demande un mot de passe
agents-ask-password-about = Votre saisie n’est pas affichée et ne va qu’à ce programme. L’agent ne la voit jamais.
agents-ask-password-guessed = C’est une supposition. Si le programme ne demande pas de mot de passe, l’agent peut écrire ici lui-même.
agents-no-password = Pas un mot de passe
agents-exact = Ce que cela fait exactement
agents-diff-none = Le texte reste tel quel.
agents-diff-large = La modification est trop grande pour être montrée ici : { $added } lignes ajoutées et { $removed } retirées.
agents-once = Autoriser une fois
agents-always-project = Toujours pour ce projet
agents-always-agent = Toujours pour cet agent
agents-always-peer = Toujours pour cette session
agents-always-allows = « { $button } » autorise désormais, sans demander :
agents-deny = Refuser
agents-answer-failed = La réponse n’est pas arrivée
agents-answer = Répondre
agents-no-answer = Passer
agents-yes = Oui
agents-no = Non
agents-open-page = Ouvrir { $host }
agents-allowed = Ce qui est toujours autorisé…
agents-allowed-in = Toujours autorisé dans { $project }
agents-allowed-none = Rien pour l’instant. Ce que vous autorisez toujours pour ce projet figure ici.
agents-allowed-failed = Ce qui est toujours autorisé n’a pas pu être lu
agents-ask-again = Redemander
agents-effort = Effort
agents-effort-default = Par défaut
agents-effort-default-detail = Ce que le modèle fait de lui-même
agents-effort-none = Aucun
agents-effort-none-detail = Répond aussitôt, pour les choses les plus simples
agents-effort-minimal = Minimal
agents-effort-minimal-detail = Rapide et peu cher, pour de petits changements
agents-effort-low = Faible
agents-effort-low-detail = Rapide, pour des tâches claires
agents-effort-medium = Moyen
agents-effort-medium-detail = Prend un peu de temps, bon pour presque tout
agents-effort-high = Élevé
agents-effort-high-detail = Plus lent et plus cher, pour les problèmes difficiles
agents-effort-xhigh = Très élevé
agents-effort-xhigh-detail = Bien plus lent et plus cher, pour les longs travaux
agents-effort-max = Maximal
agents-effort-max-detail = Le plus lent et le plus cher, quand rien d’autre ne suffit
agents-trash = Supprimées récemment
agents-trash-detail = Les sessions supprimées peuvent être récupérées pendant { $days } jours. Ensuite, elles disparaissent pour de bon.
agents-trash-when = { $project } · supprimée : { $time }
agents-bring-back = Récupérer
agents-brought-back = « { $session } » récupérée
agents-spent = Contexte et coût
agents-context-full = Contexte plein à { $percent } %
agents-dollars = { $amount } $
agents-dollars-under = moins de { $amount } $
agents-tokens = { $count } jetons
agents-tokens-of = { $count } sur { $most } jetons
agents-context = Contexte
agents-context-detail = Ce que le modèle lit à chaque message. Quand il est presque plein, le début de la session est résumé.
agents-cost = Coût jusqu’ici
agents-cost-detail = Avec les agents que cette session a lancés
agents-cost-unknown = Inconnu
agents-cost-unknown-detail = lys ne connaît pas le prix de tous les modèles de cette session. Vous pouvez l’indiquer chez le fournisseur, dans les réglages.
agents-cost-flat = Sans facturation au jeton
agents-cost-over = plus de { $cost }
agents-read-new = Lu
agents-read-again = Relu
agents-read-again-detail = Le modèle le connaissait encore, ce qui coûte moins
agents-wrote = Écrit
agents-fold = Résumer maintenant
agents-fold-failed = La session n’a pas pu être résumée
agents-review = Examiner…
agents-review-project = Ce qu’apporte le projet…
agents-review-failed = Ce qu’apporte le projet n’a pas pu être lu
agents-brings = Ce projet apporte { $what }. Rien n’est utilisé tant que vous ne faites pas confiance au projet.
agents-brings-changed = Ceci a changé depuis que vous faites confiance au projet : { $what }.
agents-brings-hooks = { $count ->
    [one] { $count } hook
   *[other] { $count } hooks
}
agents-brings-servers = { $count ->
    [one] { $count } serveur MCP
   *[other] { $count } serveurs MCP
}
agents-brings-commands = { $count ->
    [one] { $count } commande
   *[other] { $count } commandes
}
agents-brings-skills = { $count ->
    [one] { $count } compétence
   *[other] { $count } compétences
}
agents-brings-agents = { $count ->
    [one] { $count } type d’agent
   *[other] { $count } types d’agent
}
agents-brings-hook = Hook { $name }
agents-brings-server = Serveur MCP { $name }
agents-brings-command = Commande { $name }
agents-brings-skill = Compétence { $name }
agents-brings-agent = Agent { $name }
agents-brings-nothing = Ce projet n’apporte ni hooks, ni serveurs MCP, ni commandes.
agents-brings-problem = Ceci ne peut pas être utilisé : { $why }
agents-brings-long = C’est trop long pour être affiché ici. Ouvrez le fichier pour le lire.
agents-trust-ask = Faire confiance à { $project } ?
agents-trusted = Vous faites confiance à { $project }
agents-trust-means = Si vous lui faites confiance, ses hooks et ses serveurs MCP s’exécutent avec vos droits, sans demander. Le reste est ce qui est dit aux agents. Si quelque chose change, on vous demande à nouveau. Une session déjà commencée ne reçoit pas de nouveaux serveurs MCP.
agents-trust = Faire confiance à ce projet
agents-trust-end = Ne plus faire confiance
agents-trust-not = Ne pas faire confiance
agents-trusts = Vous faites confiance à { $project }
agents-trusts-not = Vous ne faites plus confiance à { $project }
agents-trust-stale = Le projet a changé depuis que vous l’avez examiné
agents-go-back = Revenir en arrière…
agents-go-back-here = Revenir avant ceci…
agents-only-files = Fichiers seuls
agents-back-choose = Revenir avant quel message ?
agents-back-earlier = Pour des messages plus anciens, cliquez d’abord sur « Afficher ce qui précède » au-dessus de la conversation.
agents-back-failed = La session n’a pas pu revenir en arrière
agents-back-busy = La session ou une autre de ce projet est au travail
agents-back-both = La conversation et les fichiers
agents-back-conversation = Seulement la conversation
agents-back-files = Seulement les fichiers
agents-back-ask = Revenir avant « { $text } » ?
agents-back-drops = Ce qui a été dit à partir de là disparaît, et votre message revient dans le champ.
agents-back-undo = Vous pouvez annuler cela.
agents-back-undone = Annuler le retour en arrière
agents-back-do = Revenir en arrière
agents-went-back = Revenu avant « { $text } »
agents-back-created = { $path } revient
agents-back-changed = { $path } reprend son ancien contenu
agents-back-deleted = { $path } est supprimé
agents-back-by-other = { $change }, pas par cette session
agents-back-not-kept = Les fichiers n’ont pas été conservés à ce moment-là : seule la conversation revient en arrière.
agents-back-same = Les fichiers du projet sont comme ils étaient alors.
agents-back-count = { $count ->
    [one] { $count } fichier du projet change :
   *[other] { $count } fichiers du projet changent :
}
agents-back-others = { $count ->
    [one] { $count } d’entre eux a été écrit en dernier par vous ou un autre programme, pas par cette session.
   *[other] { $count } d’entre eux ont été écrits en dernier par vous ou un autre programme, pas par cette session.
}
agents-back-more = et { $count } de plus
agents-back-stays = Ceci ne peut pas être annulé : ce que les commandes ont fait, les fichiers hors du projet et ceux que git ignore.
agents-back-left = { $count ->
    [one] { $count } fichier a été écrit entre-temps et reste tel quel : { $files }
   *[other] { $count } fichiers ont été écrits entre-temps et restent tels quels : { $files }
}
agents-editor = Écrire dans votre éditeur
agents-editor-none = Définissez $VISUAL ou $EDITOR pour écrire dans un éditeur
agents-editor-failed = Impossible de reprendre le texte de votre éditeur
agents-find = Rechercher dans la conversation
agents-find-nth = { $nth } sur { $count }
agents-find-before = Plus tôt
agents-find-after = Plus tard
agents-more-actions = Plus d’actions
agents-add = Ajouter des fichiers, des commandes et plus
agents-add-mention = Mentionner un fichier du projet
agents-add-command = Exécuter une commande
agents-changes = Modifications
agents-approvals = Quand il demande
agents-approvals-rules = Demander d’abord
agents-approvals-rules-detail = Demande avant les commandes, et avant les modifications visées par vos règles
agents-approvals-all = Ne jamais demander
agents-approvals-all-detail = Exécute et modifie tout sans demander, sauf ce que vos règles refusent
agents-tokens-thousands = { $count } k tokens
agents-did-run =
    { $count ->
        [one] une commande exécutée
       *[other] { $count } commandes exécutées
    }
agents-did-read =
    { $count ->
        [one] un fichier lu
       *[other] { $count } fichiers lus
    }
agents-did-search =
    { $count ->
        [one] une recherche
       *[other] { $count } recherches
    }
agents-did-edit =
    { $count ->
        [one] un fichier modifié
       *[other] { $count } fichiers modifiés
    }
agents-did-fetch =
    { $count ->
        [one] une page ouverte
       *[other] { $count } pages ouvertes
    }
agents-did-other =
    { $count ->
        [one] une étape
       *[other] { $count } étapes
    }
agents-field-new = Demandez un changement dans { $project }, ou posez une question
agents-field-goes-on = Répondre…
agents-new-ask = Que faisons-nous dans { $project } ?
agents-new-project = Projet : { $project }
agents-recent = Récentes
agents-folded = { $count ->
    [one] { $count } session
   *[other] { $count } sessions
}
agents-fold-project = Replier ou déplier le projet
agents-copy = Copier
agents-copy-message = Copier le message
agents-open-picture = Ouvrir l’image
agents-open-picture-failed = L’image n’a pas pu être ouverte
agents-always-what = Qu’autorise « { $button } » ?
agents-approvals-edits = Modifier librement
agents-approvals-edits-detail = Ne demande jamais avant de modifier les fichiers du projet, mais toujours avant les commandes
agents-never-ask = Ne jamais demander dans cette session ?
agents-never-ask-means = Les agents dans { $project } pourront exécuter toute commande et modifier tout fichier que vous pouvez modifier, sans demander.
agents-never-ask-ends = Ce que vos règles refusent reste refusé. Cela ne vaut que pour cette session.
agents-place = Où travailler
agents-place-project = Dans { $project }
agents-place-project-detail = Modifie directement vos fichiers
agents-place-copy = Dans une copie
agents-place-copy-detail = Vos fichiers restent tels quels jusqu’à ce que vous repreniez les changements
agents-place-from = Le point de départ de la copie
agents-place-now = Dans l’état actuel
agents-place-now-on = { $branch }, dans l’état actuel
agents-place-now-detail = Avec ce que vous n’avez pas encore validé
agents-copy-on = Travaille dans une copie, sur { $branch }
agents-copy-bring = Reprendre les changements
agents-copy-open = Ouvrir le dossier
agents-copy-drop = Jeter la copie…
agents-copy-keep = La garder
agents-copy-brought = { $count ->
    [one] { $count } fichier repris dans { $project }
   *[other] { $count } fichiers repris dans { $project }
}
agents-copy-nothing = { $project } a déjà tout
agents-copy-clashes = Rien n’a été repris
agents-copy-clashes-means = Ces fichiers ont changé dans la copie et dans { $project }, aux mêmes endroits. Demandez de les fusionner dans la copie, ou modifiez-les vous-même :
agents-copy-bring-failed = Les changements n’ont pas pu être repris
agents-copy-busy = La session est au travail
agents-copy-look-failed = La copie n’a pas pu être lue
agents-copy-stale = La copie a changé depuis que vous l’avez examinée
agents-copy-drop-failed = La copie n’a pas pu être jetée
agents-copy-dropped = La copie n’est plus là, et la session continue dans { $project }
agents-copy-drop-ask = Jeter la copie ?
agents-copy-files = { $count ->
    [one] { $count } fichier modifié n’est que dans la copie :
   *[other] { $count } fichiers modifiés ne sont que dans la copie :
}
agents-copy-commits = { $count ->
    [one] { $count } commit n’est que dans la copie :
   *[other] { $count } commits ne sont que dans la copie :
}
agents-copy-ignored = Les fichiers que git ignore disparaissent aussi :
agents-copy-drop-means = Cela ne peut pas être annulé. La conversation reste.
agents-copy-drop-do = Jeter
agents-clear = Effacer
agents-choose = Choisir
agents-copied = Copié
agents-scroll = Défiler
agents-models-failed = Impossible de charger les modèles
agents-question-of = Question { $nth } sur { $count }
agents-goal = Objectif…
agents-goal-clear = Retirer l’objectif
agents-goal-ask = Que doit atteindre cette session ?
agents-goal-means = L’agent travaille jusqu’à ce que ce soit atteint. Chaque fois qu’il a fini, un modèle vérifie l’objectif, jusqu’à { $count } fois après votre dernier message, et dit ce qui manque.
agents-goal-set = Fixer l’objectif
agents-goal-not-set = Impossible de fixer l’objectif
agents-goal-not-cleared = Impossible de retirer l’objectif
agents-goal-line = Objectif : { $goal }
agents-goal-open = Pas encore atteint
agents-goal-met = Atteint
agents-goal-asks = Arrêté : il a besoin de vous
agents-goal-cancelled = Arrêté par vous
agents-goal-failed = Arrêté par une erreur
agents-goal-spent = Arrêté : toujours pas atteint
agents-goal-unjudged = Arrêté : l’objectif n’a pas pu être vérifié
agents-goal-resumes = Votre prochain message le fait continuer.
agents-goal-rounds = { $count ->
    [one] vérifié une fois
   *[other] vérifié { $count } fois
}
agents-judging = Vérifie l’objectif
