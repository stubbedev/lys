### lysctl portal

portal-summary = Lo que se concedió a las aplicaciones a través del portal del escritorio, y sus diálogos
portal-service-permissions = el almacén de permisos
portal-service-dialogs = los diálogos del portal
portal-accepted = aceptado
portal-declined = rechazado
portal-label-table = Tabla
portal-label-entry = Entrada
portal-label-granted = Concedido
portal-error-no-image = el diálogo { $dialog } no muestra ninguna imagen

## list-permissions
portal-list-permissions = Listar lo que se concedió a cada aplicación a través del portal
portal-list-permissions-help = Lista las pantallas que una aplicación puede volver a compartir, sus dispositivos, sus atajos y todo lo demás que haya pedido.
portal-list-permissions-empty = No se concedió nada a ninguna aplicación.

## revoke-permission
portal-revoke-permission = Retirar lo que se concedió a una aplicación
portal-revoke-permission-help = La aplicación tendrá que volver a pedirlo. Sin entrada se retira todo lo de la tabla.
portal-revoke-permission-app = El ID de una aplicación, tal como lo muestra list-permissions
portal-revoke-permission-table = La tabla en la que está el permiso
portal-revoke-permission-entry = La entrada de la tabla, como camera
portal-revoke-permission-example-1 = retirar la cámara
portal-revoke-permission-example-2 = retirar todas las pantallas que se pueden volver a compartir
portal-revoked = retirados
portal-permissions = { $count ->
    [one] permiso
   *[other] permisos
}

## show-dialog
portal-show-dialog = Mostrar un diálogo del portal, como cuando lo pide una aplicación
portal-show-dialog-help = La respuesta no tiene efecto, salvo mostrarse: ninguna aplicación recibe un archivo, una pantalla ni un permiso. Sirve para probar un tema o para trabajar en los diálogos.
portal-show-dialog-dialog = El diálogo que se mostrará
portal-show-dialog-image = La imagen del diálogo del fondo de pantalla
portal-show-dialog-example-1 = mostrar el diálogo que abre archivos
portal-show-dialog-example-2 = mostrar el que usa una aplicación para fijar el fondo de pantalla
