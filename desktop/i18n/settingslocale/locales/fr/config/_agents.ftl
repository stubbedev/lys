### lys-shell Configuration - Agents

settings-agents-model = Modèle
    .description = Ce qu’une nouvelle session interroge

settings-agents-small-model = Petit modèle
    .description = Écrit les titres et les résumés, évalue les objectifs et fait les recherches ; un petit est plus rapide et coûte moins

settings-agents-effort = Effort
    .description = Combien le modèle réfléchit dans une nouvelle session. Davantage prend plus de temps et coûte plus cher.

settings-agents-small-effort = Effort du petit modèle
    .description = Pour les titres, les résumés et les objectifs, et dans les agents qui l’utilisent

settings-agents-max-output = Réponse la plus longue
    .description = En jetons, avec ce que le modèle pense avant. Zéro utilise 32 000.

enum-agent-effort-default = Par défaut
enum-agent-effort-none = Aucun
enum-agent-effort-minimal = Minimal
enum-agent-effort-low = Faible
enum-agent-effort-medium = Moyen
enum-agent-effort-high = Élevé
enum-agent-effort-xhigh = Très élevé
enum-agent-effort-max = Maximal

settings-agents-approvals = Nouvelles sessions
    .description = « Modifier librement » demande toujours avant les commandes et avant les changements dans .git. « Ne jamais demander » ne demande rien.

enum-agent-approvals-rules = Demander d’abord
enum-agent-approvals-edits = Modifier librement
enum-agent-approvals-never = Ne jamais demander

settings-agents-notifications = Notifications
    .description = Pour les sessions qui ne sont pas affichées là où vous tapez

enum-agent-notifications-always = Toujours
enum-agent-notifications-questions = Quand une question attend
enum-agent-notifications-never = Jamais

settings-agents-search-provider = Moteur de recherche
    .description = Brave Search et Tavily demandent une clé d’API, SearXNG est le vôtre

settings-agents-search-url = Adresse
    .description = Où se trouve votre SearXNG ; il doit répondre en JSON

enum-agent-search-provider-off = Désactivé
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = Serveurs MCP
    .description = Serveurs dont les agents ont les outils
settings-agents-hooks = Hooks
    .description = Programmes qui s’exécutent à certains moments d’une session et peuvent refuser ce qui va se passer
settings-agents-language-servers = Serveurs de langage
    .description = En plus de ceux qui sont connus, ou à leur place

## Agent Extensions

settings-agents-hook-event = Quand
settings-agents-hook-command = Commande
settings-agents-hook-matcher = Seulement pour
settings-agents-hook-name = Nom
settings-agents-hook-timeout-seconds = Peut durer
enum-agent-hook-event-PreToolUse = Avant un outil
enum-agent-hook-event-PostToolUse = Après un outil
enum-agent-hook-event-UserPromptSubmit = Avant une demande
enum-agent-hook-event-SessionStart = Au début d’une session
enum-agent-hook-event-Stop = Après la dernière réponse
enum-agent-hook-event-SubagentStop = Quand un agent d’aide a fini
enum-agent-hook-event-PreCompact = Avant de résumer
enum-agent-hook-event-PostCompact = Après avoir résumé
settings-agents-mcp-server-enabled = Les agents l’ont
settings-agents-mcp-server-command = Commande
settings-agents-mcp-server-env = Variables
settings-agents-mcp-server-url = Adresse
settings-agents-mcp-server-transport = Protocole
settings-agents-mcp-server-headers = En-têtes
settings-agents-mcp-server-only-tools = Outils
settings-agents-mcp-server-timeout-seconds = Peut mettre à démarrer
enum-agent-m-c-p-transport-http = HTTP
enum-agent-m-c-p-transport-sse = SSE (ancien)
settings-agents-mcp-oauth-client-id = ID client
settings-agents-mcp-oauth-client-secret = Secret client
settings-agents-mcp-oauth-issuer = Émetteur
settings-agents-mcp-oauth-callback-port = Port, 0 pour n’importe lequel
settings-agents-language-server-command = Commande
settings-agents-language-server-languages = Langages
settings-agents-language-server-roots = Fichiers d’un projet
