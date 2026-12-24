### lysctl portal

portal-summary = Ce qui a été accordé aux applications par le portail du bureau, et ses boîtes de dialogue
portal-service-permissions = le magasin des autorisations
portal-service-dialogs = les boîtes de dialogue du portail
portal-accepted = accepté
portal-declined = refusé
portal-label-table = Table
portal-label-entry = Entrée
portal-label-granted = Accordé
portal-error-no-image = la boîte de dialogue { $dialog } n’affiche pas d’image

## list-permissions
portal-list-permissions = Lister ce qui a été accordé à chaque application par le portail
portal-list-permissions-help = Elle liste les écrans qu’une application peut partager de nouveau, ses périphériques, ses raccourcis et tout ce qu’elle a demandé d’autre.
portal-list-permissions-empty = Rien n’a été accordé à aucune application.

## revoke-permission
portal-revoke-permission = Retirer ce qui a été accordé à une application
portal-revoke-permission-help = L’application devra redemander. Sans entrée, toute la table est retirée.
portal-revoke-permission-app = L’ID d’une application, tel que list-permissions l’affiche
portal-revoke-permission-table = La table dans laquelle se trouve l’autorisation
portal-revoke-permission-entry = L’entrée de la table, par exemple camera
portal-revoke-permission-example-1 = retirer la caméra
portal-revoke-permission-example-2 = retirer chaque écran qui peut être partagé de nouveau
portal-revoked = retiré
portal-permissions = { $count ->
    [one] autorisation
   *[other] autorisations
}

## show-dialog
portal-show-dialog = Afficher une boîte de dialogue du portail, comme lorsqu’une application la demande
portal-show-dialog-help = La réponse n’a aucun effet, sinon d’être affichée : aucune application ne reçoit de fichier, d’écran ou d’autorisation. Cela sert à essayer un thème ou à travailler sur les boîtes de dialogue.
portal-show-dialog-dialog = La boîte de dialogue à afficher
portal-show-dialog-image = L’image de la boîte de dialogue du fond d’écran
portal-show-dialog-example-1 = afficher la boîte de dialogue d’ouverture de fichiers
portal-show-dialog-example-2 = afficher celle avec laquelle une application définit le fond d’écran
