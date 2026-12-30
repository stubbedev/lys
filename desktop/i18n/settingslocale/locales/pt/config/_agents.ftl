### lys-shell Configuration - Agentes

settings-agents-model = Modelo
    .description = A que recorre uma nova sessão

settings-agents-small-model = Modelo pequeno
    .description = Escreve títulos e resumos e procura coisas; um pequeno é mais rápido e custa menos

settings-agents-approvals = Novas sessões
    .description = «Editar livremente» continua a perguntar antes dos comandos e das alterações em .git. «Nunca perguntar» não pergunta nada.

enum-agent-approvals-rules = Perguntar antes
enum-agent-approvals-edits = Editar livremente
enum-agent-approvals-never = Nunca perguntar

settings-agents-search-provider = Motor de pesquisa
    .description = O Brave Search e o Tavily precisam de uma chave de API, o SearXNG é o seu

settings-agents-search-url = Endereço
    .description = Onde está o seu SearXNG; tem de responder com JSON

enum-agent-search-provider-off = Desligado
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
