### Agents Dropdown

dropdown-agents-title = Agentes
dropdown-agents-waiting = Le espera
dropdown-agents-working = Trabajando
dropdown-agents-recent = Recientes
dropdown-agents-new = Sesión nueva
dropdown-agents-empty-title = No pasa nada ahora
dropdown-agents-empty-description = Las sesiones aparecen aquí mientras trabajan y cuando le esperan
dropdown-agents-window-failed = No se pudo abrir Agentes
dropdown-agents-answer-failed = La respuesta no llegó

## Bar Module

agents-idle = No pasa nada ahora
agents-failed = Falló
agents-waiting = { $count ->
    [one] Una le espera
   *[other] { $count } le esperan
}
agents-working = { $count ->
    [one] Una trabaja
   *[other] { $count } trabajan
}
