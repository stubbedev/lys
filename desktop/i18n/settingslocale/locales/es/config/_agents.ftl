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

## Agent Extensions

settings-agents-hook-event = Cuándo
settings-agents-hook-command = Orden
settings-agents-hook-matcher = Solo para
settings-agents-hook-name = Nombre
settings-agents-hook-timeout-seconds = Puede tardar
enum-agent-hook-event-PreToolUse = Antes de una herramienta
enum-agent-hook-event-PostToolUse = Después de una herramienta
enum-agent-hook-event-UserPromptSubmit = Antes de una petición
enum-agent-hook-event-SessionStart = Al empezar una sesión
enum-agent-hook-event-Stop = Después de la última respuesta
enum-agent-hook-event-SubagentStop = Cuando acaba un agente ayudante
enum-agent-hook-event-PreCompact = Antes de resumir
enum-agent-hook-event-PostCompact = Después de resumir
settings-agents-mcp-server-enabled = Los agentes lo tienen
settings-agents-mcp-server-command = Orden
settings-agents-mcp-server-env = Variables
settings-agents-mcp-server-url = Dirección
settings-agents-mcp-server-transport = Protocolo
settings-agents-mcp-server-headers = Cabeceras
settings-agents-mcp-server-only-tools = Herramientas
settings-agents-mcp-server-timeout-seconds = Puede tardar en empezar
enum-agent-m-c-p-transport-http = HTTP
enum-agent-m-c-p-transport-sse = SSE (antiguo)
settings-agents-mcp-oauth-client-id = ID de cliente
settings-agents-mcp-oauth-client-secret = Secreto de cliente
settings-agents-mcp-oauth-issuer = Emisor
settings-agents-mcp-oauth-callback-port = Puerto, 0 para cualquiera
settings-agents-language-server-command = Orden
settings-agents-language-server-languages = Lenguajes
settings-agents-language-server-roots = Archivos de un proyecto
