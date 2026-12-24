### lysctl widget

widget-summary = Les widgets personnalisés de la barre, et les notifications éclair
widget-label-label = Libellé
widget-error-label-or-preset = donnez un libellé ou un préréglage
widget-error-percentage = le pourcentage { $percentage } n’est pas compris entre 0 et 100
widget-error-duration = la durée { $duration } n’est pas comprise entre { $shortest } et { $longest }

## list
widget-list = Lister les widgets personnalisés par leur ID
widget-list-empty = Les réglages n’ont aucun widget personnalisé.

## update
widget-update = Donner un texte à afficher à un widget personnalisé
widget-update-help = Il est lu comme ce qu’affiche la commande propre du widget : un texte simple, ou du JSON avec text, alt, percentage, class et tooltip.
widget-update-example-1 = afficher un texte
widget-update-example-2 = lui donner aussi une classe pour le style
widget-update-example-3 = afficher ce qu’une autre commande écrit dans celle-ci
widget-update-widget = L’ID du widget, tel que list l’affiche
widget-update-text = Ce qu’il faut afficher

## list-presets
widget-list-presets = Lister les notifications éclair des réglages dont toast peut partir
widget-list-presets-empty = Les réglages n’ont aucun préréglage de notification éclair.

## toast
widget-toast = Afficher un message à l’écran un instant
widget-toast-help = Un préréglage de osd.presets donne le libellé et l’icône omis. Un LABEL vide n’affiche qu’une icône.
widget-toast-example-1 = afficher un texte et une icône
widget-toast-example-2 = afficher un niveau
widget-toast-example-3 = afficher un préréglage pendant cinq secondes
widget-toast-label = Ce qu’elle dit ; nécessaire sans préréglage
widget-toast-preset = L’ID du préréglage de départ, tel que list-presets l’affiche
widget-toast-icon = Le nom d’une icône
widget-toast-class = Une classe par laquelle un style personnalisé la sélectionne
widget-toast-percentage = Le niveau d’une barre, de 0 à 100
widget-toast-duration = Combien de temps elle s’affiche, au lieu de la durée des réglages
