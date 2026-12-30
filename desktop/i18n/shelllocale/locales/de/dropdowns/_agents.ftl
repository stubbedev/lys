### Agents Dropdown

dropdown-agents-title = Agenten
dropdown-agents-waiting = Wartet auf Sie
dropdown-agents-working = Arbeitet
dropdown-agents-recent = Kürzlich
dropdown-agents-new = Neue Sitzung
dropdown-agents-empty-title = Gerade passiert nichts
dropdown-agents-empty-description = Sitzungen erscheinen hier, während sie arbeiten und wenn sie auf Sie warten
dropdown-agents-window-failed = Agenten konnte nicht geöffnet werden
dropdown-agents-answer-failed = Die Antwort kam nicht an

## Bar Module

agents-idle = Gerade passiert nichts
agents-failed = Fehlgeschlagen
agents-waiting = { $count ->
    [one] Eine wartet auf Sie
   *[other] { $count } warten auf Sie
}
agents-working = { $count ->
    [one] Eine arbeitet
   *[other] { $count } arbeiten
}
