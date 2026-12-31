### lys-shell Configuration - Agents

settings-agents-model = Model
    .description = What a new session asks

settings-agents-small-model = Small Model
    .description = Writes titles and summaries, judges goals and looks things up; a small one is faster and costs less

settings-agents-effort = Effort
    .description = How much the model thinks in a new session. More takes longer and costs more.

settings-agents-small-effort = Effort of the Small Model
    .description = For titles, summaries and goals, and in agents that have it

settings-agents-max-output = Longest Answer
    .description = In tokens, with what the model thinks before it. Zero uses 32,000.

enum-agent-effort-default = Default
enum-agent-effort-none = None
enum-agent-effort-minimal = Minimal
enum-agent-effort-low = Low
enum-agent-effort-medium = Medium
enum-agent-effort-high = High
enum-agent-effort-xhigh = Very High
enum-agent-effort-max = Max

settings-agents-approvals = New Sessions
    .description = Edit Freely still asks before commands, and before changes in .git. Never Ask does not ask at all.

enum-agent-approvals-rules = Ask First
enum-agent-approvals-edits = Edit Freely
enum-agent-approvals-never = Never Ask

settings-agents-notifications = Notifications
    .description = About sessions that are not on screen where you type

enum-agent-notifications-always = Always
enum-agent-notifications-questions = When a Question Waits
enum-agent-notifications-never = Never

settings-agents-search-provider = Search Provider
    .description = Brave Search and Tavily need an API key, SearXNG is your own

settings-agents-search-url = Address
    .description = Where your SearXNG is; it has to answer with JSON

enum-agent-search-provider-off = Off
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
settings-agents-mcp-servers = MCP Servers
    .description = Servers whose tools the agents have
settings-agents-hooks = Hooks
    .description = Programs that run at moments of a session and may refuse what is about to happen
settings-agents-language-servers = Language Servers
    .description = Those beside the ones that are known, or in their place

## Agent Extensions

settings-agents-hook-event = When
settings-agents-hook-command = Command
settings-agents-hook-matcher = Only For
settings-agents-hook-name = Name
settings-agents-hook-timeout-seconds = May Take
enum-agent-hook-event-PreToolUse = Before a Tool
enum-agent-hook-event-PostToolUse = After a Tool
enum-agent-hook-event-UserPromptSubmit = Before a Prompt
enum-agent-hook-event-SessionStart = As a Session Begins
enum-agent-hook-event-Stop = After the Last Answer
enum-agent-hook-event-SubagentStop = When a Helping Agent Is Done
enum-agent-hook-event-PreCompact = Before Summing Up
enum-agent-hook-event-PostCompact = After Summing Up
settings-agents-mcp-server-enabled = The agents have it
settings-agents-mcp-server-command = Command
settings-agents-mcp-server-env = Variables
settings-agents-mcp-server-url = Address
settings-agents-mcp-server-transport = Protocol
settings-agents-mcp-server-headers = Headers
settings-agents-mcp-server-only-tools = Tools
settings-agents-mcp-server-timeout-seconds = May Take to Start
enum-agent-m-c-p-transport-http = HTTP
enum-agent-m-c-p-transport-sse = SSE (Older)
settings-agents-mcp-oauth-client-id = Client ID
settings-agents-mcp-oauth-client-secret = Client Secret
settings-agents-mcp-oauth-issuer = Issuer
settings-agents-mcp-oauth-callback-port = Port, 0 for Any
settings-agents-language-server-command = Command
settings-agents-language-server-languages = Languages
settings-agents-language-server-roots = Files of a Project
