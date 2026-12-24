### lysctl login

login-summary = La pantalla de inicio de sesión y el cambio a otro usuario
login-service-display-manager = el gestor de pantalla
login-service-lock-screen = la pantalla de bloqueo
login-error-run = ejecutar { $program } { $mode }

## switch-user
login-switch-user = Bloquear las sesiones en marcha y mostrar la pantalla de inicio de sesión para otro usuario
login-switch-user-help = Solo pueden hacerlo root y los usuarios con una sesión iniciada desde la pantalla de inicio de sesión.

## apply-config
login-apply-config = Cambiar la pantalla de inicio de sesión a los ajustes de inicio de sesión de un archivo
login-apply-config-help = El archivo contiene una tabla login, o sus claves en el nivel superior. La respuesta indica el archivo en el que se escribió el cambio. Sin una sesión iniciada desde la pantalla de inicio de sesión, polkit pide un administrador. Donde greetd gestiona la pantalla de inicio de sesión, root la cambia con { $program } apply-config.
login-apply-config-file = El archivo YAML
login-apply-config-example-1 = mostrar lo que greeter.yaml establece en la próxima pantalla de inicio de sesión

## record-cursor
login-record-cursor = Hacer que la próxima pantalla de inicio de sesión muestre el cursor de esta sesión
login-record-cursor-help = Lee XCURSOR_THEME, y XCURSOR_SIZE o HYPRCURSOR_SIZE. { $shell } lo hace al arrancar.
login-record-cursor-none = La sesión no indica ningún cursor, así que no se guardó nada

## check-pam
login-check-pam = Comprobar que la pantalla de bloqueo puede desbloquearle mediante un servicio PAM
login-check-pam-help = No pide ninguna contraseña ni cuenta ningún intento fallido. Falla con el motivo cuando el servicio no puede.
login-check-pam-service = El servicio PAM
login-check-pam-example-1 = comprobar el servicio antes de que login.lock.pam-service lo indique
