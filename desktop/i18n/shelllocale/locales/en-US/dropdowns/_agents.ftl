### Agents Dropdown

dropdown-agents-title = Agents
dropdown-agents-waiting = Waiting for you
dropdown-agents-working = Working
dropdown-agents-recent = Recent
dropdown-agents-new = New Session
dropdown-agents-empty-title = Nothing is going on
dropdown-agents-empty-description = Sessions show up here while they work, and when they wait for you
dropdown-agents-window-failed = Could not open Agents
dropdown-agents-answer-failed = Could not send the answer

## Bar Module

agents-idle = Nothing is going on
agents-failed = Failed
agents-waiting = { $count ->
    [one] One waits for you
   *[other] { $count } wait for you
}
agents-working = { $count ->
    [one] One is working
   *[other] { $count } are working
}
