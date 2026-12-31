### lys-shell Configuration - Agenti

settings-agents-model = Modello
    .description = A cosa si rivolge una nuova sessione

settings-agents-small-model = Modello piccolo
    .description = Scrive titoli e riassunti, valuta gli obiettivi e fa ricerche; uno piccolo è più veloce e costa meno

settings-agents-effort = Impegno
    .description = Quanto pensa il modello in una nuova sessione. Di più richiede più tempo e costa di più.

settings-agents-small-effort = Impegno del modello piccolo
    .description = Per titoli, riassunti e obiettivi, e negli agenti che lo usano

settings-agents-max-output = Risposta più lunga
    .description = In token, con ciò che il modello pensa prima. Zero usa 32.000.

enum-agent-effort-default = Predefinito
enum-agent-effort-none = Nessuno
enum-agent-effort-minimal = Minimo
enum-agent-effort-low = Basso
enum-agent-effort-medium = Medio
enum-agent-effort-high = Alto
enum-agent-effort-xhigh = Molto alto
enum-agent-effort-max = Massimo

settings-agents-approvals = Nuove sessioni
    .description = “Modifica liberamente” chiede comunque prima dei comandi e delle modifiche in .git. “Non chiedere mai” non chiede nulla.

enum-agent-approvals-rules = Chiedi prima
enum-agent-approvals-edits = Modifica liberamente
enum-agent-approvals-never = Non chiedere mai

settings-agents-notifications = Notifiche
    .description = Per le sessioni che non sono visibili dove stai scrivendo

enum-agent-notifications-always = Sempre
enum-agent-notifications-questions = Quando una domanda attende
enum-agent-notifications-never = Mai

settings-agents-search-provider = Motore di ricerca
    .description = Brave Search e Tavily richiedono una chiave API, SearXNG è il tuo

settings-agents-search-url = Indirizzo
    .description = Dove si trova il tuo SearXNG; deve rispondere in JSON

enum-agent-search-provider-off = Disattivata
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = Server MCP
    .description = Server i cui strumenti sono a disposizione degli agenti
settings-agents-hooks = Hook
    .description = Programmi eseguiti in certi momenti di una sessione che possono rifiutare ciò che sta per accadere
settings-agents-language-servers = Server di linguaggio
    .description = Oltre a quelli noti, o al loro posto

## Agent Extensions

settings-agents-hook-event = Quando
settings-agents-hook-command = Comando
settings-agents-hook-matcher = Solo per
settings-agents-hook-name = Nome
settings-agents-hook-timeout-seconds = Può durare
enum-agent-hook-event-PreToolUse = Prima di uno strumento
enum-agent-hook-event-PostToolUse = Dopo uno strumento
enum-agent-hook-event-UserPromptSubmit = Prima di una richiesta
enum-agent-hook-event-SessionStart = All’inizio di una sessione
enum-agent-hook-event-Stop = Dopo l’ultima risposta
enum-agent-hook-event-SubagentStop = Quando un agente d’aiuto ha finito
enum-agent-hook-event-PreCompact = Prima di riassumere
enum-agent-hook-event-PostCompact = Dopo aver riassunto
settings-agents-mcp-server-enabled = Gli agenti lo hanno
settings-agents-mcp-server-command = Comando
settings-agents-mcp-server-env = Variabili
settings-agents-mcp-server-url = Indirizzo
settings-agents-mcp-server-transport = Protocollo
settings-agents-mcp-server-headers = Intestazioni
settings-agents-mcp-server-only-tools = Strumenti
settings-agents-mcp-server-timeout-seconds = Può impiegare ad avviarsi
enum-agent-m-c-p-transport-http = HTTP
enum-agent-m-c-p-transport-sse = SSE (precedente)
settings-agents-mcp-oauth-client-id = ID client
settings-agents-mcp-oauth-client-secret = Segreto client
settings-agents-mcp-oauth-issuer = Emittente
settings-agents-mcp-oauth-callback-port = Porta, 0 per qualsiasi
settings-agents-language-server-command = Comando
settings-agents-language-server-languages = Linguaggi
settings-agents-language-server-roots = File di un progetto
