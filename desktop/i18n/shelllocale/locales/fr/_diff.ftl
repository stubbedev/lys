### Différences entre deux textes

diff-unchanged = { $count ->
    [one] { $count } ligne inchangée
    [many] { $count } de lignes inchangées
   *[other] { $count } lignes inchangées
}
diff-line = Ligne { $line }
diff-lines = Lignes { $first }–{ $last }
