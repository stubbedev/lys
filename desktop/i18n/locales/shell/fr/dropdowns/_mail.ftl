### Menu déroulant du courrier

dropdown-mail-title = Courrier
dropdown-mail-empty-title = Aucun compte de messagerie
dropdown-mail-empty-description = Ajoutez-en un dans les Paramètres, sous Courrier
dropdown-mail-error-title = Impossible de compter le courrier non lu
dropdown-mail-account-error = Comptage impossible
dropdown-mail-sign-in = Connexion requise
dropdown-mail-no-unread = Aucun courrier non lu
dropdown-mail-peek-error = Le nouveau courrier n’a pas pu être lu
mail-mark-read = Marquer comme lu
mail-archive = Archiver
mail-open = Ouvrir dans Mail
dropdown-mail-mark-read-failed = Le message n’a pas pu être marqué comme lu
dropdown-mail-archive-failed = Le message n’a pas pu être archivé
dropdown-mail-open-failed = Le message n’a pas pu être ouvert
dropdown-mail-message-gone = Le message n’existe plus
dropdown-mail-client-missing = Le client de messagerie lys-mail n’est pas installé
dropdown-mail-no-subject = (Sans objet)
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
mail-notification-look = Coup d'œil
