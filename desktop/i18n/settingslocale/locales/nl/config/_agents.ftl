### lys-shell Configuration - Agenten

settings-agents-model = Model
    .description = Wat een nieuwe sessie vraagt

settings-agents-small-model = Klein model
    .description = Schrijft titels en samenvattingen en zoekt dingen op; een klein model is sneller en kost minder

settings-agents-approvals = Nieuwe sessies
    .description = ‘Vrij bewerken’ vraagt nog steeds vóór opdrachten en vóór wijzigingen in .git. ‘Nooit vragen’ vraagt helemaal niets.

enum-agent-approvals-rules = Eerst vragen
enum-agent-approvals-edits = Vrij bewerken
enum-agent-approvals-never = Nooit vragen

settings-agents-search-provider = Zoekprovider
    .description = Brave Search en Tavily hebben een API-sleutel nodig, SearXNG is van uzelf

settings-agents-search-url = Adres
    .description = Waar uw SearXNG staat; het moet met JSON antwoorden

enum-agent-search-provider-off = Uit
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
