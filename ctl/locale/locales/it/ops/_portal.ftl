### lysctl portal

portal-summary = Ciò che è stato concesso alle app tramite il portale del desktop, e i suoi dialoghi
portal-service-permissions = l’archivio dei permessi
portal-service-dialogs = i dialoghi del portale
portal-accepted = accettato
portal-declined = rifiutato
portal-label-table = Tabella
portal-label-entry = Voce
portal-label-granted = Concesso
portal-error-no-image = il dialogo { $dialog } non mostra immagini

## list-permissions
portal-list-permissions = Elenca ciò che è stato concesso a ogni app tramite il portale
portal-list-permissions-help = Elenca gli schermi che un’app può condividere di nuovo, i suoi dispositivi, le sue scorciatoie e tutto il resto che ha chiesto.
portal-list-permissions-empty = A nessuna app è stato concesso nulla.

## revoke-permission
portal-revoke-permission = Revoca ciò che è stato concesso a un’app
portal-revoke-permission-help = L’app dovrà chiedere di nuovo. Senza una voce revoca tutto ciò che è nella tabella.
portal-revoke-permission-app = L’ID di un’app, come lo mostra list-permissions
portal-revoke-permission-table = La tabella in cui si trova il permesso
portal-revoke-permission-entry = La voce della tabella, come camera
portal-revoke-permission-example-1 = revoca la fotocamera
portal-revoke-permission-example-2 = revoca ogni schermo che può essere condiviso di nuovo
portal-revoked = revocati
portal-permissions = { $count ->
    [one] permesso
   *[other] permessi
}

## show-dialog
portal-show-dialog = Mostra un dialogo del portale, come quando lo chiede un’app
portal-show-dialog-help = La risposta non ha effetto, se non essere stampata: nessuna app riceve un file, uno schermo o un permesso. Serve a provare un tema o a lavorare sui dialoghi.
portal-show-dialog-dialog = Il dialogo da mostrare
portal-show-dialog-image = L’immagine del dialogo dello sfondo
portal-show-dialog-example-1 = mostra il dialogo che apre i file
portal-show-dialog-example-2 = mostra quello con cui un’app imposta lo sfondo
