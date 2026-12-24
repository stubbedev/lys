### lysctl portal

portal-summary = What apps were granted through the desktop portal, and its dialogs
portal-service-permissions = the permission store
portal-service-dialogs = the portal dialogs
portal-accepted = accepted
portal-declined = declined
portal-label-table = Table
portal-label-entry = Entry
portal-label-granted = Granted
portal-error-no-image = the { $dialog } dialog shows no image

## list-permissions
portal-list-permissions = List what each app was granted through the portal
portal-list-permissions-help = It lists the screens an app may share again, its devices, its shortcuts, and whatever else it asked for.
portal-list-permissions-empty = No app was granted anything.

## revoke-permission
portal-revoke-permission = Take back what an app was granted
portal-revoke-permission-help = The app has to ask again. Without an entry it takes back every one of the table.
portal-revoke-permission-app = The ID of an app, as list-permissions shows it
portal-revoke-permission-table = The table that the permission is in
portal-revoke-permission-entry = The entry of the table, as camera
portal-revoke-permission-example-1 = take back the camera
portal-revoke-permission-example-2 = take back every screen that may be shared again
portal-revoked = revoked
portal-permissions = { $count ->
    [one] permission
   *[other] permissions
}

## show-dialog
portal-show-dialog = Show a dialog of the portal, as an app that asks for it does
portal-show-dialog-help = Nothing comes of the answer, but that it is printed: no app gets a file, a screen or a permission. It is for trying a theme, or for working on the dialogs.
portal-show-dialog-dialog = The dialog to show
portal-show-dialog-image = The image in the wallpaper dialog
portal-show-dialog-example-1 = show the dialog that opens files
portal-show-dialog-example-2 = show the one that an app sets the wallpaper with
