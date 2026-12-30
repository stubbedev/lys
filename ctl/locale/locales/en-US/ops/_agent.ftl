### lysctl agent

agent-service = the coding agents
agent-summary = The sessions of the coding agents and their models
agent-param-session = The id of a session, or the beginning of one
agent-unknown = unknown
agent-label-session = Session
agent-label-title = Title
agent-label-project = Project
agent-label-model = Model
agent-label-changed = Changed
agent-label-cost = Cost
agent-label-window = Context
agent-label-output = Longest answer
agent-label-reads = A million read
agent-label-writes = A million written
agent-by-user = You
agent-by-agent = Agent
agent-by-session = Another session
agent-empty = There are no sessions.
agent-models-empty = There are no models. Add a provider in Settings.
agent-error-limit = there cannot be fewer than none
agent-error-none-deleted = no deleted session has the id { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } deleted sessions have an id that begins with { $name }
    }

## list
agent-list = List the sessions, the last changed first
agent-list-project = The folder of the only project to list
agent-list-limit = How many to list at most

## show
agent-show = Print what was said in a session

## rename
agent-rename = Give a session another title
agent-rename-title = The title it is to have

## stop
agent-stop = Stop what a session is doing
agent-stop-help = The prompts that wait in it are dropped.

## delete
agent-delete = Delete a session
agent-delete-help = lysctl agent restore brings it back for 30 days.

## restore
agent-restore = Bring a deleted session back

## models
agent-models = List the models that a session may use
agent-models-help = What a model costs is for a million tokens, in US dollars.
