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
