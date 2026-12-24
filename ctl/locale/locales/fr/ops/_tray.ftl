### lysctl tray

tray-summary = Les éléments que les applications placent dans la zone de notification, et leurs menus
tray-service = la zone de notification
tray-gone = retiré
tray-label-menu = Menu
tray-label-entry = Entrée
tray-label-enabled = Disponible
tray-param-item = L’ID ou le titre d’un élément, tels que list les affiche
tray-error-no-item = aucun élément de la zone de notification ne s’appelle { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } éléments de la zone de notification s’appellent { $name } ; désignez-en un par son ID
    }
tray-error-no-choice = aucun choix ne s’appelle { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } choix s’appellent { $name } ; désignez-en un par son ID
    }

## list
tray-list = Lister les éléments de la zone de notification
tray-list-help = Un élément est { $active }, { $passive } quand son application n’a rien à signaler, ou { $attention } quand il demande votre attention.
tray-list-empty = La zone de notification est vide.

## activate
tray-activate = Faire ce que fait un clic sur un élément
tray-activate-help = C’est son application qui en décide. Un élément qui n’a qu’un menu ne peut pas être activé.

## menu
tray-menu = Lister ce qui peut être choisi dans le menu d’un élément
tray-menu-help = Une entrée de sous-menu est listée après les noms des sous-menus qui la contiennent. Une application peut renuméroter ses entrées chaque fois que son menu s’ouvre.
tray-menu-empty = Le menu est vide.

## choose
tray-choose = Choisir une entrée dans le menu d’un élément
tray-choose-entry = L’ID ou le libellé d’une entrée, tels que menu les affiche
tray-choose-example-1 = choisir une entrée par son libellé

## watch
tray-watch = Afficher chaque élément maintenant et chaque fois qu’il apparaît, change ou disparaît
