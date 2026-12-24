### Portal Dialogs

portal-unnamed-app = Una aplicación
portal-allow = Permitir
portal-allow-once = Permitir una vez
portal-allow-chat = Siempre en este chat
portal-tool-title = ¿Permitir { $tool }?
portal-permission = Permiso
portal-deny = Denegar
portal-cancel = Cancelar

## Authentication
portal-auth-title = Se requiere autenticación
portal-auth-submit = Autenticar
portal-auth-detail = { $label }: { $value }

## Account information
portal-account-title = ¿Compartir la información de la cuenta?
portal-account-reason = Una aplicación solicita su nombre y su avatar.
portal-account-share = Compartir
portal-account-choose-picture = Elegir imagen…
portal-account-remove-picture = Quitar imagen

## Passwords
portal-password = Contraseña
portal-password-repeat = Repita la contraseña
portal-password-wrong = La contraseña no es correcta. Inténtelo de nuevo.
portal-password-empty = Introduzca una contraseña.
portal-password-mismatch = Las contraseñas no coinciden.
portal-password-unlock = Desbloquear
portal-password-continue = Continuar

## Wallpaper
portal-wallpaper-title = ¿Establecer como fondo de pantalla?
portal-wallpaper-set = Establecer fondo

## USB devices
portal-usb-title = ¿Permitir el acceso a dispositivos USB?
portal-usb-body = La aplicación puede usar los dispositivos que deje marcados hasta que lo revoque.
portal-usb-read-only = { $device }: solo lectura
portal-usb-read-write = { $device }: lectura y escritura

## Launchers
portal-install-title = ¿Instalar «{ $name }»?
portal-install-title-unnamed = ¿Instalar el lanzador?
portal-install-target = Abre { $address }
portal-install = Instalar

## Applications
portal-open-title = Abrir con
portal-open-target = Elija una aplicación para abrir «{ $target }».
portal-open-search = Buscar aplicaciones…
portal-open-always = Usar siempre para este tipo de archivo
portal-open = Abrir

## Global shortcuts
portal-shortcuts-title = Atajos globales
portal-shortcuts-allow = ¿Permitir atajos globales?
portal-shortcuts-in-background = Funcionan mientras la aplicación está en segundo plano.
portal-shortcuts-unidentified = No se pudo identificar esta aplicación, así que solo duran hasta que cierre esta sesión.
portal-shortcuts-none = Esta aplicación no tiene atajos asignados.
portal-shortcuts-config-keys = Sus teclas se definen en los atajos de su compositor.
portal-shortcuts-config-bind = Asígnelo en su compositor
portal-shortcuts-line = • { $shortcut }: { $keys }
portal-shortcuts-used-here = { $shortcut } ya usa { $keys }
portal-shortcuts-used = Otro atajo ya usa { $keys }.
portal-shortcuts-refused = { $keys } no puede ser un atajo global.
portal-shortcuts-unknown-key = { $keys } no es una tecla válida para un atajo.
portal-shortcuts-save = Guardar
portal-shortcuts-done = Hecho
portal-shortcuts-close = Cerrar

## Remote control and input capture
portal-device-keyboard = su teclado
portal-device-pointer = su puntero
portal-device-touchscreen = su pantalla táctil
# { $items } are one or more phrases with commas between them, { $last } the last one
portal-phrases = { $items } y { $last }
portal-remote-title = ¿Permitir el control remoto?
# { $asks } lists the next three
portal-remote-asks = Pide { $asks }.
portal-remote-control = controlar { $devices }
portal-remote-screen = ver su pantalla
portal-remote-clipboard = usar su portapapeles
portal-remote-nothing = Pide una sesión de escritorio remoto sin dispositivos.
portal-capture-title = ¿Permitir la captura de la entrada?
portal-capture-body = Pide tomar { $devices } cuando el puntero empuje más allá de un borde de la pantalla, para controlar otro equipo. Super+Escape lo devuelve.

## Screenshot
portal-screenshot-title = Hacer una captura de pantalla
portal-screenshot-subtitle = Elija qué capturar.
portal-screenshot-take = Capturar
portal-screenshot-grab = Capturar
portal-screenshot-screen = Toda la pantalla
portal-screenshot-window = Una ventana
portal-screenshot-area = Un área
portal-screenshot-pointer = Mostrar el puntero

## Virtual display
portal-virtual-title = ¿Añadir una pantalla virtual?
portal-virtual-body = Quiere añadir una pantalla virtual: su escritorio se extiende a una pantalla nueva que solo ella muestra, y se pueden mover ventanas a ella.
portal-virtual-add = Añadir pantalla

## The app’s key in the vault
portal-secret-title = ¿Guardar la clave de esta aplicación en Bitwarden?
portal-secret-body = La clave cifra las contraseñas que guarda esta aplicación. En su bóveda de Bitwarden sobrevive a una reinstalación y es la misma en todos los equipos donde use la bóveda. En cualquier caso, queda una copia en el llavero de este equipo.
portal-secret-keep = En la bóveda
portal-secret-local = Solo en este equipo

## Background
portal-background-title = { $app } se ejecuta en segundo plano
portal-background-body = No tiene ninguna ventana abierta. ¿Permitir que siga en ejecución?
portal-background-forbid = Prohibir

## Reminder of a shared screen
portal-reminder-title = { $app } puede compartir su pantalla sin preguntar
portal-reminder-body = { $days ->
    [one] Lo permitió hace un día. ¿Seguir permitiéndolo?
   *[other] Lo permitió hace { $days } días. ¿Seguir permitiéndolo?
}
portal-reminder-keep = Mantener
portal-reminder-revoke = Revocar
portal-reminder-settings = Abrir ajustes

## Inhibitors
portal-inhibit-reason = Solicitado por la aplicación
