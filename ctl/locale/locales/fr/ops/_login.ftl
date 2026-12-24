### lysctl login

login-summary = L’écran de connexion, et le passage à un autre utilisateur
login-service-display-manager = le gestionnaire d’affichage
login-service-lock-screen = l’écran de verrouillage
login-error-run = exécuter { $program } { $mode }

## switch-user
login-switch-user = Verrouiller les sessions ouvertes et afficher l’écran de connexion pour un autre utilisateur
login-switch-user-help = Seuls root et les utilisateurs dont la session a été ouverte depuis l’écran de connexion le peuvent.

## apply-config
login-apply-config = Appliquer à l’écran de connexion les réglages de connexion d’un fichier
login-apply-config-help = Le fichier contient une table login, ou ses clés au premier niveau. La réponse indique le fichier dans lequel la modification a été écrite. Sans session ouverte depuis l’écran de connexion, polkit demande un administrateur. Là où greetd gère l’écran de connexion, root le modifie avec { $program } apply-config.
login-apply-config-file = Le fichier YAML
login-apply-config-example-1 = afficher ce que greeter.yaml règle sur le prochain écran de connexion

## record-cursor
login-record-cursor = Faire afficher au prochain écran de connexion le curseur de cette session
login-record-cursor-help = Lit XCURSOR_THEME, et XCURSOR_SIZE ou HYPRCURSOR_SIZE. { $shell } le fait à son démarrage.
login-record-cursor-none = La session n’indique aucun curseur, rien n’a donc été enregistré

## check-pam
login-check-pam = Vérifier que l’écran de verrouillage peut vous déverrouiller via un service PAM
login-check-pam-help = Aucun mot de passe n’est demandé et aucun échec n’est compté. Échoue avec la raison quand le service ne le peut pas.
login-check-pam-service = Le service PAM
login-check-pam-example-1 = vérifier le service avant que login.lock.pam-service le nomme
