### lysctl session

session-summary = Bloquear la sesión, cerrarla y suspender o apagar el equipo
session-service = la sesión
session-service-login-manager = el gestor de inicio de sesión
session-error-no-sleep = logind no tiene ninguna suspensión llamada { $value }

## lock
session-lock = Bloquear la sesión y volver cuando esté bloqueada
session-lock-help = Falla, y la sesión no se bloquea, mientras login.lock.enabled esté desactivado o si el compositor rechaza el bloqueo.

## logout
session-logout = Cerrar la sesión
session-logout-help = lys-wm termina si está en marcha. Si no, logind termina la sesión de quien llama, o la gráfica si no tiene ninguna.
session-logout-confirm = ¿Cerrar la sesión y todas sus aplicaciones?

## suspend
session-suspend = Suspender o hibernar el equipo
session-suspend-help = { $auto } suspende, e hiberna más tarde donde logind lo permite sin preguntar. La forma en que duermen la política de inactividad y el menú de apagado la fija idle.suspend-action.
session-suspend-how = Cómo dormir
session-suspend-example-1 = escribir la memoria en el disco y apagar

## reboot
session-reboot = Reiniciar el equipo
session-reboot-confirm = ¿Reiniciar el equipo y cerrar todas las aplicaciones?

## shutdown
session-shutdown = Apagar el equipo
session-shutdown-confirm = ¿Apagar el equipo y cerrar todas las aplicaciones?
