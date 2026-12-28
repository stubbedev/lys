### Diferenças entre dois textos

diff-unchanged = { $count ->
    [one] { $count } linha inalterada
    [many] { $count } de linhas inalteradas
   *[other] { $count } linhas inalteradas
}
diff-line = Linha { $line }
diff-lines = Linhas { $first }–{ $last }
