### Diferencias entre dos textos

diff-unchanged = { $count ->
    [one] { $count } línea sin cambios
    [many] { $count } de líneas sin cambios
   *[other] { $count } líneas sin cambios
}
diff-line = Línea { $line }
diff-lines = Líneas { $first }–{ $last }
