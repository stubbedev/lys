### lysctl session

session-summary = Verrouiller la session, se déconnecter, et mettre en veille ou éteindre la machine
session-service = la session
session-service-login-manager = le gestionnaire de connexions
session-error-no-sleep = logind ne connaît aucune veille nommée { $value }

## lock
session-lock = Verrouiller la session, et revenir une fois qu’elle est verrouillée
session-lock-help = Échoue, et la session n’est pas verrouillée, tant que login.lock.enabled est désactivé ou si le compositeur refuse le verrouillage.

## logout
session-logout = Se déconnecter de la session
session-logout-help = lys-wm se termine s’il tourne. Sinon logind termine la session de l’appelant, ou la session graphique s’il n’en a pas.
session-logout-confirm = Se déconnecter et fermer toutes les applications de la session ?

## suspend
session-suspend = Mettre la machine en veille, ou en hibernation
session-suspend-help = { $auto } met en veille, puis en hibernation plus tard là où logind le permet sans demander. La façon dont la politique d’inactivité et le menu d’alimentation mettent en veille est idle.suspend-action.
session-suspend-how = Comment mettre en veille
session-suspend-example-1 = écrire la mémoire sur le disque et éteindre

## reboot
session-reboot = Redémarrer la machine
session-reboot-confirm = Redémarrer la machine et fermer toutes les applications ?

## shutdown
session-shutdown = Éteindre la machine
session-shutdown-confirm = Éteindre la machine et fermer toutes les applications ?
