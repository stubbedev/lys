### lysctl portal

portal-summary = Was Apps über das Desktop-Portal gewährt wurde, und seine Dialoge
portal-service-permissions = der Berechtigungsspeicher
portal-service-dialogs = die Portal-Dialoge
portal-accepted = angenommen
portal-declined = abgelehnt
portal-label-table = Tabelle
portal-label-entry = Eintrag
portal-label-granted = Gewährt
portal-error-no-image = der Dialog { $dialog } zeigt kein Bild

## list-permissions
portal-list-permissions = Auflisten, was jeder App über das Portal gewährt wurde
portal-list-permissions-help = Aufgelistet werden die Bildschirme, die eine App erneut teilen darf, ihre Geräte, ihre Tastenkürzel und alles andere, worum sie gebeten hat.
portal-list-permissions-empty = Keiner App wurde etwas gewährt.

## revoke-permission
portal-revoke-permission = Zurücknehmen, was einer App gewährt wurde
portal-revoke-permission-help = Die App muss erneut fragen. Ohne Eintrag wird alles in der Tabelle zurückgenommen.
portal-revoke-permission-app = Die ID einer App, wie list-permissions sie zeigt
portal-revoke-permission-table = Die Tabelle, in der die Berechtigung steht
portal-revoke-permission-entry = Der Eintrag der Tabelle, etwa camera
portal-revoke-permission-example-1 = die Kamera zurücknehmen
portal-revoke-permission-example-2 = jeden Bildschirm zurücknehmen, der erneut geteilt werden darf
portal-revoked = zurückgenommen
portal-permissions = { $count ->
    [one] Berechtigung
   *[other] Berechtigungen
}

## show-dialog
portal-show-dialog = Einen Dialog des Portals zeigen, wie ihn eine App anfordert
portal-show-dialog-help = Aus der Antwort folgt nichts, außer dass sie ausgegeben wird: Keine App erhält eine Datei, einen Bildschirm oder eine Berechtigung. Es dient dazu, ein Thema auszuprobieren oder an den Dialogen zu arbeiten.
portal-show-dialog-dialog = Der zu zeigende Dialog
portal-show-dialog-image = Das Bild im Hintergrundbild-Dialog
portal-show-dialog-example-1 = den Dialog zum Öffnen von Dateien zeigen
portal-show-dialog-example-2 = den Dialog zeigen, mit dem eine App das Hintergrundbild setzt
