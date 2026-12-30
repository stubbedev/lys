### lys-shell Configuration - Agents

settings-agents-model = Modèle
    .description = Ce qu’une nouvelle session interroge

settings-agents-small-model = Petit modèle
    .description = Écrit les titres et les résumés et fait les recherches ; un petit est plus rapide et coûte moins

settings-agents-approvals = Nouvelles sessions
    .description = « Modifier librement » demande toujours avant les commandes et avant les changements dans .git. « Ne jamais demander » ne demande rien.

enum-agent-approvals-rules = Demander d’abord
enum-agent-approvals-edits = Modifier librement
enum-agent-approvals-never = Ne jamais demander

settings-agents-search-provider = Moteur de recherche
    .description = Brave Search et Tavily demandent une clé d’API, SearXNG est le vôtre

settings-agents-search-url = Adresse
    .description = Où se trouve votre SearXNG ; il doit répondre en JSON

enum-agent-search-provider-off = Désactivé
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
