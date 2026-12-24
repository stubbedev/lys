### Portal Dialogs

portal-unnamed-app = Une application
portal-allow = Autoriser
portal-allow-once = Autoriser une fois
portal-allow-chat = Toujours pour cette discussion
portal-tool-title = Autoriser { $tool } ?
portal-permission = Autorisation
portal-deny = Refuser
portal-cancel = Annuler

## Authentication
portal-auth-title = Authentification requise
portal-auth-submit = S’authentifier
portal-auth-detail = { $label } : { $value }

## Account information
portal-account-title = Partager les informations du compte ?
portal-account-reason = Une application demande votre nom et votre avatar.
portal-account-share = Partager
portal-account-choose-picture = Choisir une image…
portal-account-remove-picture = Supprimer l’image

## Passwords
portal-password = Mot de passe
portal-password-repeat = Répétez le mot de passe
portal-password-wrong = Le mot de passe est incorrect. Réessayez.
portal-password-empty = Saisissez un mot de passe.
portal-password-mismatch = Les mots de passe ne correspondent pas.
portal-password-unlock = Déverrouiller
portal-password-continue = Continuer

## Wallpaper
portal-wallpaper-title = Définir comme fond d’écran ?
portal-wallpaper-set = Définir le fond d’écran

## USB devices
portal-usb-title = Autoriser l’accès aux périphériques USB ?
portal-usb-body = L’application peut utiliser les périphériques cochés jusqu’à ce que vous révoquiez l’accès.
portal-usb-read-only = { $device } — lecture seule
portal-usb-read-write = { $device } — lecture et écriture

## Launchers
portal-install-title = Installer « { $name } » ?
portal-install-title-unnamed = Installer le lanceur ?
portal-install-target = Ouvre { $address }
portal-install = Installer

## Applications
portal-open-title = Ouvrir avec
portal-open-target = Choisissez une application pour ouvrir « { $target } ».
portal-open-search = Rechercher des applications…
portal-open-always = Toujours utiliser pour ce type de fichier
portal-open = Ouvrir

## Global shortcuts
portal-shortcuts-title = Raccourcis globaux
portal-shortcuts-allow = Autoriser les raccourcis globaux ?
portal-shortcuts-in-background = Ils fonctionnent quand l’application est en arrière-plan.
portal-shortcuts-unidentified = Cette application n’a pas pu être identifiée : ils ne durent que jusqu’à ce qu’elle ferme cette session.
portal-shortcuts-none = Cette application n’a aucun raccourci.
portal-shortcuts-config-keys = Leurs touches se règlent dans les raccourcis de votre compositeur.
portal-shortcuts-config-bind = À associer dans votre compositeur
portal-shortcuts-line = • { $shortcut } : { $keys }
portal-shortcuts-used-here = { $shortcut } utilise déjà { $keys }
portal-shortcuts-used = Un autre raccourci utilise déjà { $keys }.
portal-shortcuts-refused = { $keys } ne peut pas être un raccourci global.
portal-shortcuts-unknown-key = { $keys } n’est pas une touche utilisable dans un raccourci.
portal-shortcuts-save = Enregistrer
portal-shortcuts-done = Terminé
portal-shortcuts-close = Fermer

## Remote control and input capture
portal-device-keyboard = votre clavier
portal-device-pointer = votre pointeur
portal-device-touchscreen = votre écran tactile
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } et { $last }
portal-remote-title = Autoriser le contrôle à distance ?
# { $asks } lists the next three
portal-remote-asks = Elle demande à { $asks }.
portal-remote-control = contrôler { $devices }
portal-remote-screen = voir votre écran
portal-remote-clipboard = utiliser votre presse-papiers
portal-remote-nothing = Elle demande une session de bureau à distance sans périphérique.
portal-capture-title = Autoriser la capture des entrées ?
portal-capture-body = Elle demande à prendre { $devices } quand le pointeur dépasse un bord de l’écran, pour contrôler un autre ordinateur. Super+Échap vous rend la main.

## Screenshot
portal-screenshot-title = Prendre une capture d’écran
portal-screenshot-subtitle = Choisissez ce qu’il faut capturer.
portal-screenshot-take = Capturer
portal-screenshot-grab = Capturer
portal-screenshot-screen = Écran entier
portal-screenshot-window = Une fenêtre
portal-screenshot-area = Une zone
portal-screenshot-pointer = Afficher le pointeur

## Virtual display
portal-virtual-title = Ajouter un écran virtuel ?
portal-virtual-body = Elle veut ajouter un écran virtuel : votre bureau s’étend sur un nouvel écran qu’elle seule affiche, et des fenêtres peuvent y être déplacées.
portal-virtual-add = Ajouter l’écran

## The app’s key in the vault
portal-secret-title = Conserver la clé de cette application dans Bitwarden ?
portal-secret-body = La clé chiffre les mots de passe enregistrés par cette application. Dans votre coffre Bitwarden, elle survit à une réinstallation et reste la même sur chaque ordinateur où vous utilisez le coffre. Une copie reste dans tous les cas dans le trousseau de cet ordinateur.
portal-secret-keep = Dans le coffre
portal-secret-local = Sur cet ordinateur

## Background
portal-background-title = { $app } s’exécute en arrière-plan
portal-background-body = Aucune fenêtre n’est ouverte. L’autoriser à continuer ?
portal-background-forbid = Interdire

## Reminder of a shared screen
portal-reminder-title = { $app } peut partager votre écran sans demander
portal-reminder-body = { $days ->
    [one] Vous l’avez autorisé il y a un jour. Continuer à l’autoriser ?
   *[other] Vous l’avez autorisé il y a { $days } jours. Continuer à l’autoriser ?
}
portal-reminder-keep = Conserver
portal-reminder-revoke = Révoquer
portal-reminder-settings = Ouvrir les paramètres

## Inhibitors
portal-inhibit-reason = Demandé par l’application
