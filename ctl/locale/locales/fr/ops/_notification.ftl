### lysctl notification

notification-summary = Les notifications et le mode Ne pas déranger
notification-service = le service de notifications
notification-param-id = L’ID d’une notification, tel que list l’affiche
notification-param-summary = Son titre, sur une ligne
notification-param-body = Ce qu’elle dit sous le titre
notification-param-app = Le nom de l’application dont elle provient, au lieu du programme qui l’envoie
notification-param-icon = Le nom d’une icône ou le chemin d’une image
notification-param-urgency = Son importance
notification-label-arrived = Arrivée
notification-label-summary = Titre
notification-label-body = Texte
notification-label-actions = Actions
notification-label-notifications = Notifications
notification-label-on-screen = À l’écran
notification-label-dnd = Ne pas déranger
notification-label-because = Raison
notification-label-until = Jusqu’à
notification-until = jusqu’à
notification-error-no-notification = il n’y a pas de notification { $id }
notification-error-until-state = une heure de fin active Ne pas déranger, ce qui n’admet aucun autre état que { $on }
notification-error-action = KEY=LABEL ou un libellé est attendu
notification-error-timeout = le délai { $timeout } n’est pas supérieur à zéro
notification-error-no-action = il faut une action, c’est-à-dire un bouton sur lequel appuyer
notification-error-unanswered = personne n’a appuyé sur un bouton de la notification

## list
notification-list = Lister les notifications reçues, les plus récentes d’abord
notification-list-help = Une notification qu’une application envoie comme transitoire s’affiche une fois et n’est pas conservée.
notification-list-limit = Combien de notifications lister
notification-list-match = Ne lister que celles qui contiennent ce texte dans l’application, le titre ou le texte, sans tenir compte de la casse
notification-list-empty = Il n’y a aucune notification.
notification-list-example-1 = lister les cinq dernières qui mentionnent une facture

## show
notification-show = Afficher une notification en entier, avec ses actions

## status
notification-status = Afficher le nombre de notifications et le mode Ne pas déranger

## create
notification-create = Envoyer une notification et afficher son ID
notification-create-help = Une notification critique reste jusqu’à ce qu’elle soit fermée et passe outre Ne pas déranger, sauf si les paramètres la retiennent.
notification-create-timeout = Combien de temps elle reste, au lieu de la durée fixée par les paramètres
notification-create-example-1 = annoncer qu’une sauvegarde est terminée
notification-create-example-2 = avertir d’un disque plein

## ask
notification-ask = Envoyer une notification avec des boutons et afficher la clé de celui qui est pressé
notification-ask-help = Une notification fermée à la place, ou sans réponse à temps, termine la commande avec le statut { $status }. { $default } est la clé d’un clic sur la notification elle-même.
notification-ask-timeout = Combien de temps attendre une réponse, au lieu de l’attendre sans limite
notification-ask-action = Un bouton, sous la forme KEY=LABEL ou d’un simple libellé
notification-ask-example-1 = afficher yes ou no
notification-ask-example-2 = attendre une minute qu’un bouton soit pressé

## invoke
notification-invoke = Choisir une action d’une notification, comme un appui sur son bouton
notification-invoke-help = L’application qui l’a envoyée doit encore être en cours d’exécution. { $default } est un clic sur la notification elle-même.
notification-invoke-action = La clé de l’action, telle que show l’affiche
notification-invoke-example-1 = ouvrir ce dont parle la notification 12

## dismiss
notification-dismiss = Fermer des notifications et les oublier

## clear
notification-clear = Fermer toutes les notifications et les oublier
notification-clear-confirm = Oublier définitivement toutes les notifications ?

## dnd
notification-dnd = Afficher, définir ou basculer Ne pas déranger
notification-dnd-help = Tant qu’il est activé, les notifications sont conservées sans être affichées.
notification-dnd-state = Si vous voulez être tranquille, au lieu de l’afficher
notification-dnd-until = L’activer jusqu’à une heure comme 17:30, ou pour un moment comme 1h
notification-dnd-example-1 = l’activer, ou le désactiver s’il est activé
notification-dnd-example-2 = l’activer jusqu’à 17 h 30
notification-dnd-example-3 = l’activer pendant 45 minutes

## watch
notification-watch = Afficher ce que status montre maintenant, puis à chaque changement

## incoming
notification-incoming = Afficher chaque notification qui arrive
notification-incoming-help = Une notification qui en remplace une autre est aussi affichée, sous le même ID, mais aucune qu’une application envoie comme transitoire.
