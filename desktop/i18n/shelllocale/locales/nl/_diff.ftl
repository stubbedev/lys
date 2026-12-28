### Verschillen tussen twee teksten

diff-unchanged = { $count ->
    [one] { $count } ongewijzigde regel
   *[other] { $count } ongewijzigde regels
}
diff-line = Regel { $line }
diff-lines = Regels { $first }–{ $last }
