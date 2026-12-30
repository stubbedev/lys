### Agents Dropdown

dropdown-agents-title = Agents
dropdown-agents-waiting = Vous attend
dropdown-agents-working = Au travail
dropdown-agents-recent = Récentes
dropdown-agents-new = Nouvelle session
dropdown-agents-empty-title = Rien en cours
dropdown-agents-empty-description = Les sessions apparaissent ici pendant qu’elles travaillent et quand elles vous attendent
dropdown-agents-window-failed = Agents n’a pas pu être ouvert
dropdown-agents-answer-failed = La réponse n’est pas arrivée

## Bar Module

agents-idle = Rien en cours
agents-failed = Échec
agents-waiting = { $count ->
    [one] Une session vous attend
   *[other] { $count } sessions vous attendent
}
agents-working = { $count ->
    [one] Une session travaille
   *[other] { $count } sessions travaillent
}
