### lys-shell Configuration - Agents

settings-agents-model = Model
    .description = What a new session asks

settings-agents-small-model = Small Model
    .description = Writes titles and summaries and looks things up; a small one is faster and costs less

settings-agents-approvals = New Sessions
    .description = Edit Freely still asks before commands, and before changes in .git. Never Ask does not ask at all.

enum-agent-approvals-rules = Ask First
enum-agent-approvals-edits = Edit Freely
enum-agent-approvals-never = Never Ask

settings-agents-search-provider = Search Provider
    .description = Brave Search and Tavily need an API key, SearXNG is your own

settings-agents-search-url = Address
    .description = Where your SearXNG is; it has to answer with JSON

enum-agent-search-provider-off = Off
enum-agent-search-provider-brave = Brave Search
enum-agent-search-provider-tavily = Tavily
enum-agent-search-provider-searxng = SearXNG
