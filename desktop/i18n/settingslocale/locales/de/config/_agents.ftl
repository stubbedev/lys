### lys-shell Configuration - Agenten

settings-agents-model = Modell
    .description = Was eine neue Sitzung fragt

settings-agents-small-model = Kleines Modell
    .description = Schreibt Titel und Zusammenfassungen und schlägt nach; ein kleines ist schneller und kostet weniger

settings-agents-approvals = Neue Sitzungen
    .description = „Frei bearbeiten“ fragt weiterhin vor Befehlen und vor Änderungen in .git. „Nie fragen“ fragt gar nicht.

enum-agent-approvals-rules = Erst fragen
enum-agent-approvals-edits = Frei bearbeiten
enum-agent-approvals-never = Nie fragen

settings-agents-search-provider = Suchanbieter
    .description = Brave Search und Tavily brauchen einen API-Schlüssel, SearXNG ist Ihr eigenes

settings-agents-search-url = Adresse
    .description = Wo Ihr SearXNG ist; es muss mit JSON antworten

enum-agent-search-provider-off = Aus
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
