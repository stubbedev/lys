### lys-shell Configuration - Agentes

settings-agents-model = Modelo
    .description = A qué pregunta una sesión nueva

settings-agents-small-model = Modelo pequeño
    .description = Escribe títulos y resúmenes, evalúa objetivos y busca cosas; uno pequeño es más rápido y cuesta menos

settings-agents-effort = Esfuerzo
    .description = Cuánto piensa el modelo en una sesión nueva. Más tarda más y cuesta más.

settings-agents-small-effort = Esfuerzo del modelo pequeño
    .description = Para títulos, resúmenes y objetivos, y en los agentes que lo usan

settings-agents-max-output = Respuesta más larga
    .description = En tokens, con lo que el modelo piensa antes. Cero usa 32 000.

enum-agent-effort-default = Predeterminado
enum-agent-effort-none = Ninguno
enum-agent-effort-minimal = Mínimo
enum-agent-effort-low = Bajo
enum-agent-effort-medium = Medio
enum-agent-effort-high = Alto
enum-agent-effort-xhigh = Muy alto
enum-agent-effort-max = Máximo

settings-agents-approvals = Sesiones nuevas
    .description = «Editar libremente» sigue preguntando antes de los comandos y de los cambios en .git. «No preguntar nunca» no pregunta nada.

enum-agent-approvals-rules = Preguntar antes
enum-agent-approvals-edits = Editar libremente
enum-agent-approvals-never = No preguntar nunca

settings-agents-notifications = Notificaciones
    .description = Sobre las sesiones que no están a la vista donde escribe

enum-agent-notifications-always = Siempre
enum-agent-notifications-questions = Cuando espera una pregunta
enum-agent-notifications-never = Nunca

settings-agents-search-provider = Buscador
    .description = Brave Search y Tavily necesitan una clave de API; SearXNG es el tuyo propio

settings-agents-search-url = Dirección
    .description = Dónde está tu SearXNG; tiene que responder con JSON

enum-agent-search-provider-off = Desactivado
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = Servidores MCP
    .description = Servidores cuyas herramientas tienen los agentes
settings-agents-hooks = Hooks
    .description = Programas que se ejecutan en ciertos momentos de una sesión y pueden rechazar lo que va a ocurrir
settings-agents-language-servers = Servidores de lenguaje
    .description = Además de los conocidos o en su lugar
