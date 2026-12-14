launcher-placeholder-search = Buscar aplicaciones, ventanas, archivos y más
launcher-placeholder-filter = Filtrar
launcher-placeholder-characters = Buscar caracteres por nombre, o escribir U+2192
launcher-placeholder-query = Buscar
launcher-actions-placeholder = Buscar acciones
launcher-marked-title = { $count ->
    [one] Un archivo marcado
   *[other] { $count } archivos marcados
}
launcher-section-answer = Respuesta
launcher-section-recent = Recientes
launcher-section-apps = Aplicaciones
launcher-section-windows = Ventanas abiertas
launcher-section-commands = Órdenes
launcher-section-links = Enlaces
launcher-section-browser = Navegador
launcher-section-settings = Configuración
launcher-section-files = Archivos
launcher-section-clipboard = Portapapeles
launcher-section-emoji = Emoji
launcher-section-characters = Caracteres
launcher-section-vault = Caja fuerte
launcher-section-web = Web
launcher-failed = { $what } ha fallado
launcher-files-show-failed = No se pudo mostrar { $what } en el gestor de archivos
launcher-no-terminal = No hay ningún emulador de terminal para ejecutar { $what }
launcher-action-open = Abrir
launcher-action-run = Ejecutar
launcher-action-run-in-terminal = Ejecutar en un terminal
launcher-action-type = Insertar
launcher-action-copy = Copiar
launcher-action-paste = Pegar
launcher-action-copy-url = Copiar URL
launcher-action-copy-name = Copiar nombre
launcher-action-copy-code-point = Copiar punto de código
launcher-action-copy-html-entity = Copiar entidad HTML
launcher-action-type-skin-tone = Escribir { $emoji } ({ $tone })
launcher-skin-tone-light = tono de piel claro
launcher-skin-tone-medium-light = tono de piel claro medio
launcher-skin-tone-medium = tono de piel medio
launcher-skin-tone-medium-dark = tono de piel oscuro medio
launcher-skin-tone-dark = tono de piel oscuro
launcher-skin-tone-not-saved = No se ha escrito nada: no se pudo guardar el tono de piel
launcher-action-copy-title = Copiar título
launcher-action-copy-path = Copiar ruta
launcher-action-copy-result = Copiar resultado
launcher-action-copy-number = Copiar número
launcher-action-copy-equation = Copiar ecuación
launcher-action-copy-command = Copiar orden
launcher-action-continue = Continuar con el resultado
launcher-action-reveal = Mostrar en la carpeta
launcher-action-open-terminal-here = Abrir un terminal aquí
launcher-action-switch-window = Cambiar a la ventana
launcher-action-close-window = Cerrar la ventana
launcher-action-forget = Olvidar
launcher-action-clear-unpinned = Borrar los no fijados
launcher-action-pin = Fijar
launcher-action-unpin = Desfijar
launcher-window-on-workspace = { $class } en el área de trabajo { $workspace }
launcher-preview-title = Título
launcher-preview-app = Aplicación
launcher-preview-workspace = Área de trabajo
launcher-preview-type = Tipo
launcher-preview-size = Tamaño
launcher-web-search = Buscar «{ $query }» en { $engine }
launcher-shell-subtitle = Orden de shell
launcher-answer-currency-source = { $amount } { $from } en { $to } · BCE, { $date }
launcher-answer-day-offset = { $time } ({ $sign }{ $days ->
    [one] { $days } día
    [many] { $days } días
   *[other] { $days } días
})
launcher-answer-currency-stale = { $source } ({ $days ->
    [one] de hace { $days } día
    [many] de hace { $days } días
   *[other] de hace { $days } días
})
launcher-answer-time-place = { $day } en { $place }
launcher-answer-days = { $days ->
    [one] { $days } día
    [many] { $days } días
   *[other] { $days } días
}
launcher-system-lock = Bloquear la pantalla
launcher-system-suspend = Suspender
launcher-system-logout = Cerrar la sesión
launcher-system-reboot = Reiniciar
launcher-system-shutdown = Apagar
launcher-system-confirm = Pulse Intro para { $what }, Esc para volver.
launcher-settings-subtitle = Página de configuración
launcher-setting-subtitle = Ajuste en { $page }
launcher-clipboard-gone = Esa entrada ya no está en el historial del portapapeles
launcher-clipboard-pinned-full = No queda espacio para entradas fijadas
launcher-clipboard-pin-failed = No se ha podido fijar la entrada
launcher-clipboard-unpin-failed = No se ha podido desfijar la entrada
launcher-clipboard-pinned = Fijado
launcher-clipboard-image = Imagen · { $mime } · { $size }
launcher-clipboard-other = { $mime } · { $size }
launcher-clipboard-no-files = Ningún archivo
launcher-clipboard-files = { $count ->
    [one] { $names } ({ $count } archivo)
   *[other] { $names } ({ $count } archivos)
}
launcher-clipboard-prompt = portapapeles
launcher-clipboard-unsupported = No hay historial del portapapeles: el compositor no admite wlr-data-control.
launcher-picker-clipboard = Historial del portapapeles
launcher-picker-emoji = Selector de emojis
launcher-picker-characters = Caracteres Unicode
launcher-picker-vault = Caja fuerte de Bitwarden
launcher-picker-bookmarks = Marcadores del navegador
launcher-picker-visited = Sitios más visitados
launcher-picker-processes = Matar proceso
launcher-script-argument-required = { $name } es obligatorio
launcher-footer-select = Seleccionar
launcher-footer-actions = Acciones
launcher-footer-complete = Completar
launcher-footer-quick-look = Vista rápida
launcher-footer-back = Atrás
launcher-footer-close = Cerrar
launcher-process-subtitle = { $memory } · PID { $pid }
launcher-process-end = Finalizar { $name }
launcher-process-force = Forzar la salida de { $name }
launcher-control-dnd-on = Activar No molestar
launcher-control-dnd-off = Desactivar No molestar
launcher-control-wifi-on = Activar Wi-Fi
launcher-control-wifi-off = Desactivar Wi-Fi
launcher-control-bluetooth-on = Activar Bluetooth
launcher-control-bluetooth-off = Desactivar Bluetooth
launcher-control-audio = Cambiar el audio a { $device }
launcher-control-audio-subtitle = Salida de audio
launcher-control-play = Reproducir multimedia
launcher-control-pause = Pausar multimedia
launcher-control-next = Pista siguiente
launcher-control-previous = Pista anterior
launcher-control-screenshot-region = Capturar una región
launcher-control-screenshot-output = Capturar la pantalla
launcher-control-screenshot-window = Capturar una ventana
launcher-control-record-start = Iniciar grabación
launcher-control-record-stop = Detener grabación
launcher-control-pick-color = Seleccionar color
launcher-control-screenshot-text = Copiar texto de la pantalla
launcher-control-screenshot-qr = Escanear código QR
launcher-control-color-copied = Se ha copiado { $color }
launcher-control-wallpaper = Elegir fondo de escritorio
launcher-wallpaper-title = Fondo de escritorio
launcher-wallpaper-placeholder = Filtrar fondos de escritorio
launcher-wallpaper-set-on = Establecer en { $monitor }
launcher-wallpaper-set-all = Establecer en todas las pantallas
launcher-wallpaper-every-display = todas las pantallas
launcher-wallpaper-none = No hay imágenes en las carpetas de fondos de escritorio
launcher-wallpaper-no-match = Ningún fondo de escritorio coincide
launcher-wallpaper-not-saved = El fondo de escritorio se muestra, pero no se ha guardado
launcher-emoji-none = No hay ninguna tabla de emojis disponible
launcher-emoji-no-match = Ningún emoji coincide
launcher-section-mail = Correo
launcher-picker-unread-mail = Correo sin leer
launcher-mail-compose = Redactar correo
launcher-mail-write-to = Escribir a { $address }
launcher-mail-new-message = Mensaje nuevo
launcher-placeholder-recipient = Nombre o dirección del destinatario
launcher-mail-unread = Sin leer
launcher-mail-from = De
launcher-mail-date = Fecha
launcher-mail-account = Cuenta
launcher-mail-gone = Ese mensaje ya no existe
launcher-mail-client-missing = El cliente de correo, lys-mail, no está instalado
launcher-mail-client-failed = No se pudo contactar con el cliente de correo
launcher-mail-archived = Archivado
launcher-mail-trashed = Movido a la papelera
launcher-mail-marked-read = Marcado como leído
launcher-mail-marked-unread = Marcado como no leído
launcher-mail-flagged = Marcado
launcher-mail-unflagged = Marca quitada
launcher-mail-undo = Deshacer
launcher-mail-attachments-title = Adjuntos de { $subject }
launcher-action-open-in-mail = Abrir en Correo
launcher-action-reply = Responder
launcher-action-reply-all = Responder a todos
launcher-action-forward = Reenviar
launcher-action-archive = Archivar
launcher-action-trash = Mover a la papelera
launcher-action-mark-read = Marcar como leído
launcher-action-mark-unread = Marcar como no leído
launcher-action-flag = Marcar
launcher-action-unflag = Quitar marca
launcher-action-attachments = Adjuntos
launcher-action-send-by-mail = Enviar por correo
