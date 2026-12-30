### lys-shell Configuration - Agenten

settings-agents-model = Modell
    .description = Was eine neue Sitzung fragt

settings-agents-small-model = Kleines Modell
    .description = Schreibt Titel und Zusammenfassungen, beurteilt Ziele und schlägt nach; ein kleines ist schneller und kostet weniger

settings-agents-effort = Aufwand
    .description = Wie viel das Modell in einer neuen Sitzung nachdenkt. Mehr dauert länger und kostet mehr.

settings-agents-small-effort = Aufwand des kleinen Modells
    .description = Für Titel, Zusammenfassungen und Ziele und in Agenten, die es haben

settings-agents-max-output = Längste Antwort
    .description = In Token, mit dem, was das Modell davor denkt. Null nutzt 32.000.

enum-agent-effort-default = Standard
enum-agent-effort-none = Keiner
enum-agent-effort-minimal = Minimal
enum-agent-effort-low = Niedrig
enum-agent-effort-medium = Mittel
enum-agent-effort-high = Hoch
enum-agent-effort-xhigh = Sehr hoch
enum-agent-effort-max = Maximal

settings-agents-approvals = Neue Sitzungen
    .description = „Frei bearbeiten“ fragt weiterhin vor Befehlen und vor Änderungen in .git. „Nie fragen“ fragt gar nicht.

enum-agent-approvals-rules = Erst fragen
enum-agent-approvals-edits = Frei bearbeiten
enum-agent-approvals-never = Nie fragen

settings-agents-notifications = Mitteilungen
    .description = Zu Sitzungen, die nicht dort zu sehen sind, wo Sie gerade tippen

enum-agent-notifications-always = Immer
enum-agent-notifications-questions = Wenn eine Frage wartet
enum-agent-notifications-never = Nie

settings-agents-search-provider = Suchanbieter
    .description = Brave Search und Tavily brauchen einen API-Schlüssel, SearXNG ist Ihr eigenes

settings-agents-search-url = Adresse
    .description = Wo Ihr SearXNG ist; es muss mit JSON antworten

enum-agent-search-provider-off = Aus
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = MCP-Server
    .description = Server, deren Werkzeuge die Agenten haben
settings-agents-hooks = Hooks
    .description = Programme, die an bestimmten Punkten einer Sitzung laufen und ablehnen können, was geschehen soll
settings-agents-language-servers = Sprachserver
    .description = Zusätzlich zu den bekannten oder an deren Stelle
