agents-read = Lire { $path }
agents-write = Écrire { $path }
agents-edit = Modifier { $path }
agents-list = Lister les fichiers de { $path }
agents-search = Rechercher { $pattern } dans { $path }
agents-run = Exécuter { $command }
agents-run-in =
    Exécuter { $command }
    dans { $dir }
agents-ask = Demander : { $questions }
agents-steps = Mettre à jour les étapes
agents-jobs-list = Lister les tâches en arrière-plan
agents-jobs-wait = Attendre les tâches en arrière-plan
agents-jobs-read-one = Lire la sortie de { $job }
agents-jobs-wait-one = Attendre { $job }
agents-jobs-stop-one = Arrêter { $job }
agents-type =
    Saisir { $text }
    dans { $command }
agents-fetch = Récupérer { $url }
agents-fetch-local =
    Récupérer { $url }
    sur votre propre machine ou réseau
agents-lsp = Interroger { $server } sur { $path }
agents-lsp-start =
    Démarrer le serveur de langage { $server } dans { $dir }
    pour { $path }. Il peut exécuter du code du projet.
agents-lsp-rename =
    Renommer { $symbol } en { $name } dans
    { $paths }
agents-mcp-start =
    Démarrer le serveur MCP { $server } du projet :
    { $command }
agents-mcp-servers = Lister les serveurs MCP
agents-mcp-tools = Lister les outils de { $server }
agents-mcp-call =
    Appeler { $tool } de { $server } avec
    { $arguments }
agents-mcp-resources = Lister les ressources de { $server }
agents-mcp-read = Lire { $uri } depuis { $server }
agents-mcp-form = { $server } demande : { $question }
agents-mcp-form-agree = { $server } demande si vous êtes d’accord
agents-mcp-form-none = Pas de réponse
agents-mcp-form-wrong = « { $answer } » ne convient pas
agents-mcp-form-integer = Un nombre entier
agents-mcp-form-number = Un nombre
agents-mcp-form-email = Une adresse e-mail
agents-mcp-form-uri = Une adresse avec son schéma, comme https://
agents-mcp-form-date = Un jour, comme 2026-01-31
agents-mcp-form-date-time = Un jour et une heure, comme 2026-01-31T12:00:00Z
agents-mcp-form-one-of = Au choix : { $choices }
agents-mcp-form-least = Au moins { $least }
agents-mcp-form-most = Au plus { $most }
agents-mcp-form-length-least = Au moins { $least } caractères
agents-mcp-form-length-most = Au plus { $most } caractères
agents-mcp-form-choices-least = Choisissez-en au moins { $least }
agents-mcp-form-choices-most = Choisissez-en au plus { $most }
agents-mcp-form-default = { $default } si laissé vide
agents-mcp-form-optional = Peut rester vide
agents-mcp-sign-in = Se connecter à { $server } avec { $host } ?
agents-mcp-sign-in-how = Ouvrez la page, connectez-vous puis revenez. Votre mot de passe ne va qu’à cette page.
agents-page-done = La connexion est terminée. Vous pouvez fermer cet onglet.
agents-page-refused = La connexion a été refusée. Fermez cet onglet et réessayez.
agents-page-stale = Cette connexion n’est pas celle qui est attendue. Fermez cet onglet et recommencez.
agents-memory-read = Lire la note { $id }
agents-memory-search = Chercher { $query } dans les notes
agents-memory-list = Lister les notes
agents-memory-delete = Supprimer la note { $id }
agents-memory-save =
    Garder une note pour les prochaines sessions de ce projet :
    { $title }
    { $content }
agents-memory-save-global =
    Garder une note pour les prochaines sessions de tous les projets :
    { $title }
    { $content }
agents-skill = Ouvrir le skill { $skill }
agents-skill-file = Lire { $file } du skill { $skill }
agents-skill-script = Elle exécute des fichiers du skill { $skill } du projet, qui sont nouveaux ou modifiés.
agents-hooks =
    Exécuter les hooks du projet à chacun de ces moments :
    { $commands }
agents-agent = Faire travailler un agent du type { $kind } : { $title }
agents-agent-worktree = Il travaille dans son propre worktree git, sur une nouvelle branche, dans .worktrees du dépôt.
agents-agent-list = Lister les agents lancés
agents-agent-wait = Attendre l’agent { $agent }
agents-agent-tell = Dire quelque chose à l’agent { $agent }
agents-agent-cancel = Annuler l’agent { $agent }
agents-covers-project = Dans chaque session du projet { $path }, jusqu’à ce que vous le retiriez.
agents-covers-worktree = Seulement pour l’agent « { $agent } » dans son worktree { $path } et pour ceux qu’il lance.
agents-covers-copy = Seulement pour cette session, dans sa copie { $path }.
agents-covers-peer = Seulement pour ce que la session « { $title } » lui fait faire.
agents-always-in = { $what }, dans { $folders } et les dossiers qu’il contient
agents-always-rule = Tout ce qui relève de la règle { $rule }
agents-always-write = Créer et modifier des fichiers
agents-always-exactly = Exécuter exactement ceci dans { $dir } : { $command }
agents-always-type = Saisir n’importe quoi dans ceci, exécuté dans { $dir } : { $command }
agents-always-command = Exécuter { $command }, quels que soient ses arguments
agents-always-files = Exécuter { $command } sur des fichiers
agents-always-fetch = Récupérer n’importe quelle page de { $host }
agents-always-search = Chercher n’importe quoi sur le web avec { $provider } ({ $host })
agents-always-mcp-call = Appeler { $tool } de { $server } avec n’importe quels arguments
agents-always-mcp-read = Tout lire de { $server }
agents-always-notes = Garder, modifier et supprimer des notes, de ce projet et pour tous les projets
agents-always-peer = Tout dire à la session « { $title } »
agents-always-worktree = Créer des worktrees git pour des agents
agents-peers-list = Lister les autres sessions du projet
agents-peers-tell =
    Dire à la session « { $title } » :
    { $text }
agents-search-web = Chercher « { $query } » sur le web avec { $provider } ({ $host })
