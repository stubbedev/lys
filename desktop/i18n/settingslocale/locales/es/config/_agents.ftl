### lys-shell Configuration - Agentes

settings-agents-model = Modelo
    .description = A qué pregunta una sesión nueva

settings-agents-small-model = Modelo pequeño
    .description = Escribe títulos y resúmenes y busca cosas; uno pequeño es más rápido y cuesta menos

settings-agents-approvals = Sesiones nuevas
    .description = «Editar libremente» sigue preguntando antes de los comandos y de los cambios en .git. «No preguntar nunca» no pregunta nada.

enum-agent-approvals-rules = Preguntar antes
enum-agent-approvals-edits = Editar libremente
enum-agent-approvals-never = No preguntar nunca

settings-agents-search-provider = Buscador
    .description = Brave Search y Tavily necesitan una clave de API; SearXNG es el suyo propio

settings-agents-search-url = Dirección
    .description = Dónde está su SearXNG; tiene que responder con JSON

enum-agent-search-provider-off = Desactivado
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
