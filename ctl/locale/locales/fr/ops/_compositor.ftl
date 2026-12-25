### lysctl compositor

compositor-summary = Le compositeur lys-wm : sa configuration, ses raccourcis et ses actions
compositor-none = aucun
compositor-label-binary = Exécutable
compositor-label-protocol = Protocole
compositor-label-config-problems = Problèmes de configuration
compositor-label-submap = Sous-carte
compositor-label-overview = Vue d’ensemble
compositor-label-reduced-motion = Animations réduites
compositor-label-cast = Partage d’écran dynamique
compositor-label-problem = Problème
compositor-label-chord = Combinaison
compositor-label-action = Action
compositor-label-flags = Options
compositor-label-surface = Surface
compositor-label-layer = Couche
compositor-label-keyboard = Clavier
compositor-label-upgraded = Mis à jour
compositor-label-process = Processus
compositor-label-clients = Clients
compositor-label-windows = Fenêtres
compositor-error-events-limited = les événements portent sur toutes les fenêtres, et certaines ne doivent pas être atteintes

## status
compositor-status = Afficher l’état du compositeur

## binary
compositor-binary = Afficher le chemin du lys-wm qu’exécute la session

## reload
compositor-reload = Relire la configuration et lister ce qui n’a pas été appliqué
compositor-reload-help = Une configuration illisible est refusée, et celle en cours reste en place.

## problems
compositor-problems = Lister ce que le dernier chargement de la configuration n’a pas appliqué
compositor-problems-empty = La configuration est entièrement appliquée.
compositor-problems-refused = La configuration a été refusée, et la précédente reste en place.

## dismiss-notice
compositor-dismiss-notice = Masquer l’avis à l’écran concernant la configuration ou une mise à jour échouée

## dispatch
compositor-dispatch = Exécuter des actions par leur nom, comme le fait un raccourci
compositor-dispatch-help = Chaque ACTION est une action avec ses arguments, entre guillemets. Elles s’exécutent dans l’ordre et d’un seul coup, et s’arrêtent à la première qui échoue. https://stubbedev.github.io/lys/wm/actions les répertorie ; la plupart ont leur propre commande sous window, workspace, output et input.
compositor-dispatch-action = Le nom d’une action, puis ses arguments
compositor-dispatch-example-1 = lancer un terminal depuis le compositeur
compositor-dispatch-example-2 = en lancer un sur l’espace de travail 3
compositor-dispatch-example-3 = montrer ce que chaque image redessine

## watch
compositor-watch = Afficher ce qui se passe jusqu’à ce que lys-wm se termine
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc décrit les événements.
compositor-watch-event = Les événements à afficher ; à défaut, tous
compositor-watch-snapshot = Afficher d’abord les événements qui construisent l’état actuel
compositor-watch-example-1 = afficher chaque événement, un objet JSON par ligne
compositor-watch-example-2 = afficher la sous-carte maintenant et à chaque changement

## binds
compositor-binds = Lister les raccourcis clavier
compositor-binds-empty = La configuration n’attribue aucune touche.

## submap
compositor-submap = Afficher ou choisir la sous-carte dont les raccourcis s’appliquent
compositor-submap-default = Les raccourcis par défaut s’appliquent.
compositor-submap-submap = Le nom de la sous-carte, ou { $reset } pour les raccourcis par défaut
compositor-submap-example-1 = passer aux raccourcis de la sous-carte resize
compositor-submap-example-2 = revenir aux raccourcis par défaut

## layers
compositor-layers = Lister les barres, les panneaux et les fonds d’écran
compositor-layers-empty = Il n’y a aucune surface de couche.

## overview
compositor-overview = Afficher si la vue d’ensemble est ouverte, ou l’ouvrir et la fermer
compositor-overview-state = L’ouvrir, la fermer ou basculer entre les deux
compositor-overview-of = Les fenêtres à montrer : celles de l’espace de travail, de la sortie ou de l’application active
compositor-overview-example-1 = ouvrir la vue d’ensemble, ou la fermer
compositor-overview-example-2 = montrer toutes les fenêtres de l’application active

## show-desktop
compositor-show-desktop = Écarter les fenêtres pour atteindre le bureau, ou les ramener
compositor-show-desktop-state = Les écarter, les ramener ou basculer entre les deux
compositor-show-desktop-all = Sur toutes les sorties au lieu de celle sous le pointeur

## cast
compositor-cast = Afficher ce que montrent les partages d’écran dynamiques
compositor-cast-help = Les commandes cast de window et output les dirigent vers l’un d’eux.
compositor-cast-window = fenêtre { $window }
compositor-cast-output = sortie { $output }
compositor-cast-nothing = rien

## stop-cast
compositor-stop-cast = Ne rien montrer dans les partages d’écran dynamiques

## upgrade
compositor-upgrade = Faire passer la session à un autre lys-wm en gardant ses fenêtres
compositor-upgrade-help = C’est refusé, et la session reste telle quelle, lorsqu’un client ne peut pas être conservé.
compositor-upgrade-binary = Le chemin du nouveau lys-wm
compositor-upgrade-notice = Afficher un refus ou un échec sur chaque sortie jusqu’à ce qu’il soit fermé
compositor-upgrade-example-1 = passer au lys-wm installé
compositor-upgrade-unchanged = non, il exécute déjà ce fichier

## exit
compositor-exit = Terminer la session
compositor-exit-confirm = Terminer la session et fermer toutes les fenêtres ?
