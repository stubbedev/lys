### Menu déroulant du courrier

dropdown-mail-title = Courrier
dropdown-mail-empty-title = Aucun compte de messagerie
dropdown-mail-empty-description = Ajoutez-en un dans les Paramètres, sous Courrier
dropdown-mail-error-title = Impossible de compter le courrier non lu
dropdown-mail-account-error = Comptage impossible
mail-notification-arrived = { $new ->
    [one] { $new } nouveau message
    [many] { $new } de nouveaux messages
   *[other] { $new } nouveaux messages
} ({ $count ->
    [one] { $count } non lu
    [many] { $count } non lus
   *[other] { $count } non lus
})
mail-notification-open = Ouvrir
