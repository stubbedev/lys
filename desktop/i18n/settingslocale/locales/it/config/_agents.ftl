### lys-shell Configuration - Agenti

settings-agents-model = Modello
    .description = A cosa si rivolge una nuova sessione

settings-agents-small-model = Modello piccolo
    .description = Scrive titoli e riassunti e fa ricerche; uno piccolo è più veloce e costa meno

settings-agents-approvals = Nuove sessioni
    .description = “Modifica liberamente” chiede comunque prima dei comandi e delle modifiche in .git. “Non chiedere mai” non chiede nulla.

enum-agent-approvals-rules = Chiedi prima
enum-agent-approvals-edits = Modifica liberamente
enum-agent-approvals-never = Non chiedere mai

settings-agents-search-provider = Motore di ricerca
    .description = Brave Search e Tavily richiedono una chiave API, SearXNG è il tuo

settings-agents-search-url = Indirizzo
    .description = Dove si trova il tuo SearXNG; deve rispondere in JSON

enum-agent-search-provider-off = Disattivata
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
