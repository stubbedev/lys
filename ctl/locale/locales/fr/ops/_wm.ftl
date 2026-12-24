### lysctl wm

wm-summary = Le compositeur lys-wm : sa configuration, ses raccourcis et ses actions
wm-none = aucun
wm-label-binary = Exécutable
wm-label-protocol = Protocole
wm-label-config-problems = Problèmes de configuration
wm-label-submap = Sous-carte
wm-label-overview = Vue d’ensemble
wm-label-reduced-motion = Animations réduites
wm-label-cast = Partage d’écran dynamique
wm-label-problem = Problème
wm-label-chord = Combinaison
wm-label-action = Action
wm-label-flags = Options
wm-label-surface = Surface
wm-label-layer = Couche
wm-label-keyboard = Clavier
wm-label-upgraded = Mis à jour
wm-label-process = Processus
wm-label-clients = Clients
wm-label-windows = Fenêtres
wm-error-events-limited = les événements portent sur toutes les fenêtres, et certaines ne doivent pas être atteintes

## status
wm-status = Afficher l’état du compositeur

## binary
wm-binary = Afficher le chemin du lys-wm qu’exécute la session

## reload
wm-reload = Relire la configuration et lister ce qui n’a pas été appliqué
wm-reload-help = Une configuration illisible est refusée, et celle en cours reste en place.

## problems
wm-problems = Lister ce que le dernier chargement de la configuration n’a pas appliqué
wm-problems-empty = La configuration est entièrement appliquée.
wm-problems-refused = La configuration a été refusée, et la précédente reste en place.

## dismiss-notice
wm-dismiss-notice = Masquer l’avis à l’écran concernant la configuration ou une mise à jour échouée

## dispatch
wm-dispatch = Exécuter des actions par leur nom, comme le fait un raccourci
wm-dispatch-help = Chaque ACTION est une action avec ses arguments, entre guillemets. Elles s’exécutent dans l’ordre et d’un seul coup, et s’arrêtent à la première qui échoue. https://stubbedev.github.io/lys/wm/actions les répertorie ; la plupart ont leur propre commande sous window, workspace, output et input.
wm-dispatch-action = Le nom d’une action, puis ses arguments
wm-dispatch-example-1 = lancer un terminal depuis le compositeur
wm-dispatch-example-2 = en lancer un sur l’espace de travail 3
wm-dispatch-example-3 = montrer ce que chaque image redessine

## watch
wm-watch = Afficher ce qui se passe jusqu’à ce que lys-wm se termine
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc décrit les événements.
wm-watch-event = Les événements à afficher ; à défaut, tous
wm-watch-snapshot = Afficher d’abord les événements qui construisent l’état actuel
wm-watch-example-1 = afficher chaque événement, un objet JSON par ligne
wm-watch-example-2 = afficher la sous-carte maintenant et à chaque changement

## binds
wm-binds = Lister les raccourcis clavier
wm-binds-empty = La configuration n’attribue aucune touche.

## submap
wm-submap = Afficher ou choisir la sous-carte dont les raccourcis s’appliquent
wm-submap-default = Les raccourcis par défaut s’appliquent.
wm-submap-submap = Le nom de la sous-carte, ou { $reset } pour les raccourcis par défaut
wm-submap-example-1 = passer aux raccourcis de la sous-carte resize
wm-submap-example-2 = revenir aux raccourcis par défaut

## layers
wm-layers = Lister les barres, les panneaux et les fonds d’écran
wm-layers-empty = Il n’y a aucune surface de couche.

## overview
wm-overview = Afficher si la vue d’ensemble est ouverte, ou l’ouvrir et la fermer
wm-overview-state = L’ouvrir, la fermer ou basculer entre les deux
wm-overview-of = Les fenêtres à montrer : celles de l’espace de travail, de la sortie ou de l’application active
wm-overview-example-1 = ouvrir la vue d’ensemble, ou la fermer
wm-overview-example-2 = montrer toutes les fenêtres de l’application active

## show-desktop
wm-show-desktop = Écarter les fenêtres pour atteindre le bureau, ou les ramener
wm-show-desktop-state = Les écarter, les ramener ou basculer entre les deux
wm-show-desktop-all = Sur toutes les sorties au lieu de celle sous le pointeur

## cast
wm-cast = Afficher ce que montrent les partages d’écran dynamiques
wm-cast-help = Les commandes cast de window et output les dirigent vers l’un d’eux.
wm-cast-window = fenêtre { $window }
wm-cast-output = sortie { $output }
wm-cast-nothing = rien

## stop-cast
wm-stop-cast = Ne rien montrer dans les partages d’écran dynamiques

## upgrade
wm-upgrade = Faire passer la session à un autre lys-wm en gardant ses fenêtres
wm-upgrade-help = C’est refusé, et la session reste telle quelle, lorsqu’un client ne peut pas être conservé.
wm-upgrade-binary = Le chemin du nouveau lys-wm
wm-upgrade-notice = Afficher un refus ou un échec sur chaque sortie jusqu’à ce qu’il soit fermé
wm-upgrade-example-1 = passer au lys-wm installé
wm-upgrade-unchanged = non, il exécute déjà ce fichier

## exit
wm-exit = Terminer la session
wm-exit-confirm = Terminer la session et fermer toutes les fenêtres ?
