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
agents-covers-session = Autorisé pour la session, cela vaut pour la session et ses agents.
agents-covers-worktree = Autorisé pour la session, cela vaut seulement pour l’agent « { $agent } » dans son worktree { $path } et pour ceux qu’il lance.
agents-covers-peer = Autorisé pour la session, cela vaut seulement pour ce que la session « { $title } » lui fait faire.
agents-peers-list = Lister les autres sessions du projet
agents-peers-tell =
    Dire à la session « { $title } » :
    { $text }
agents-search-web = Chercher « { $query } » sur le web avec { $provider } ({ $host })
