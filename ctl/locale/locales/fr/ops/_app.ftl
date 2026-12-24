### lysctl app

app-summary = Les applications installées, et laquelle ouvre quoi
app-param-app = L’id ou le nom d’une application, tels que list les affiche
app-param-type = Un type comme image/png, une extension de fichier comme .png, ou un début de lien comme https:
app-label-comment = Commentaire
app-label-command = Commande
app-label-opens = Ouvre
app-label-action = Action
app-no-opener = aucune application n’ouvre { $type }
app-error-action-and-target = une action n’ouvre pas de fichiers : donnez une cible ou une action, pas les deux
app-error-reach-portal = joindre le portail, qui garde ses propres choix par défaut
app-error-unknown-ending = aucun type de fichier connu ne se termine par { $ending }
app-error-not-type = { $value } n’est pas un type comme image/png, .png ou https:

## list
app-list = Lister les applications
app-list-all = Lister aussi les applications que les menus omettent
app-list-empty = Il n’y a aucune application.

## show
app-show = Afficher une application, sa commande et ses actions

## start
app-start = Lancer une application, sur des fichiers ou des liens s’il y en a
app-start-help = L’application survit au terminal depuis lequel elle est lancée.
app-start-example-1 = ouvrir un lien dans Firefox
app-start-example-2 = la lancer avec l’une des actions que show liste
app-start-target = Un fichier ou un lien à ouvrir
app-start-action = L’une des actions de l’application

## run
app-run = Exécuter une commande qui survit au terminal
app-run-help = La commande s’exécute sans shell, sans entrée ni sortie, dans le dossier courant. Mettez -- devant une commande qui a ses propres options.
app-run-example-1 = lire un fichier jusqu’à la fermeture de mpv
app-run-example-2 = exécuter une ligne de shell
app-run-command = Le programme, puis ses arguments

## openers
app-openers = Lister les applications qui ouvrent un type et marquer celle par défaut
app-openers-example-1 = lister ce qui ouvre un document PDF
app-openers-empty = Aucune application n’ouvre ce type.

## default
app-default = Afficher ou choisir l’application qui ouvre un type
app-default-help = Sans APP, celle par défaut est affichée.
app-default-example-1 = afficher ce qui ouvre un document PDF
app-default-example-2 = ouvrir les liens dans Firefox
app-default-app = L’id ou le nom de l’application à utiliser désormais

## reset-default
app-reset-default = Laisser à nouveau le système choisir l’application qui ouvre un type
