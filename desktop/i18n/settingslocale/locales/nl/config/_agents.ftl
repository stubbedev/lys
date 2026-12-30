### lys-shell Configuration - Agenten

settings-agents-model = Model
    .description = Wat een nieuwe sessie vraagt

settings-agents-small-model = Klein model
    .description = Schrijft titels en samenvattingen, beoordeelt doelen en zoekt dingen op; een klein model is sneller en kost minder

settings-agents-effort = Inspanning
    .description = Hoeveel het model in een nieuwe sessie nadenkt. Meer duurt langer en kost meer.

settings-agents-small-effort = Inspanning van het kleine model
    .description = Voor titels, samenvattingen en doelen, en in agenten die het hebben

settings-agents-max-output = Langste antwoord
    .description = In tokens, met wat het model ervoor denkt. Nul gebruikt 32.000.

enum-agent-effort-default = Standaard
enum-agent-effort-none = Geen
enum-agent-effort-minimal = Minimaal
enum-agent-effort-low = Laag
enum-agent-effort-medium = Gemiddeld
enum-agent-effort-high = Hoog
enum-agent-effort-xhigh = Zeer hoog
enum-agent-effort-max = Maximaal

settings-agents-approvals = Nieuwe sessies
    .description = ‘Vrij bewerken’ vraagt nog steeds vóór opdrachten en vóór wijzigingen in .git. ‘Nooit vragen’ vraagt helemaal niets.

enum-agent-approvals-rules = Eerst vragen
enum-agent-approvals-edits = Vrij bewerken
enum-agent-approvals-never = Nooit vragen

settings-agents-notifications = Meldingen
    .description = Over sessies die niet te zien zijn waar je typt

enum-agent-notifications-always = Altijd
enum-agent-notifications-questions = Als er een vraag wacht
enum-agent-notifications-never = Nooit

settings-agents-search-provider = Zoekprovider
    .description = Brave Search en Tavily hebben een API-sleutel nodig, SearXNG is van jezelf

settings-agents-search-url = Adres
    .description = Waar je SearXNG staat; het moet met JSON antwoorden

enum-agent-search-provider-off = Uit
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = MCP-servers
    .description = Servers waarvan de agenten de hulpmiddelen hebben
settings-agents-hooks = Hooks
    .description = Programma’s die op bepaalde momenten van een sessie draaien en kunnen weigeren wat er gaat gebeuren
settings-agents-language-servers = Taalservers
    .description = Naast de bekende, of in plaats daarvan
