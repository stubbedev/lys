### lys-shell Configuration - Agentes

settings-agents-model = Modelo
    .description = A que recorre uma nova sessão

settings-agents-small-model = Modelo pequeno
    .description = Escreve títulos e resumos, avalia objetivos e procura coisas; um pequeno é mais rápido e custa menos

settings-agents-effort = Esforço
    .description = Quanto o modelo pensa numa nova sessão. Mais demora mais e custa mais.

settings-agents-small-effort = Esforço do modelo pequeno
    .description = Para títulos, resumos e objetivos, e nos agentes que o usam

settings-agents-max-output = Resposta mais longa
    .description = Em tokens, com o que o modelo pensa antes. Zero usa 32 000.

enum-agent-effort-default = Predefinido
enum-agent-effort-none = Nenhum
enum-agent-effort-minimal = Mínimo
enum-agent-effort-low = Baixo
enum-agent-effort-medium = Médio
enum-agent-effort-high = Alto
enum-agent-effort-xhigh = Muito alto
enum-agent-effort-max = Máximo

settings-agents-approvals = Novas sessões
    .description = «Editar livremente» continua a perguntar antes dos comandos e das alterações em .git. «Nunca perguntar» não pergunta nada.

enum-agent-approvals-rules = Perguntar antes
enum-agent-approvals-edits = Editar livremente
enum-agent-approvals-never = Nunca perguntar

settings-agents-notifications = Notificações
    .description = Sobre as sessões que não estão à vista onde escreve

enum-agent-notifications-always = Sempre
enum-agent-notifications-questions = Quando uma pergunta espera
enum-agent-notifications-never = Nunca

settings-agents-search-provider = Motor de pesquisa
    .description = O Brave Search e o Tavily precisam de uma chave de API, o SearXNG é o seu

settings-agents-search-url = Endereço
    .description = Onde está o seu SearXNG; tem de responder com JSON

enum-agent-search-provider-off = Desligado
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = Servidores MCP
    .description = Servidores cujas ferramentas os agentes têm
settings-agents-hooks = Hooks
    .description = Programas que são executados em certos momentos de uma sessão e podem recusar o que está prestes a acontecer
settings-agents-language-servers = Servidores de linguagem
    .description = Além dos conhecidos, ou em vez deles
