### lysctl notification

notification-summary = Las notificaciones y el modo No molestar
notification-service = el servicio de notificaciones
notification-param-id = El ID de una notificación, tal como lo muestra list
notification-param-summary = Su título, en una línea
notification-param-body = Lo que dice bajo el título
notification-param-app = El nombre de la aplicación de la que viene, en lugar del programa que la envía
notification-param-icon = El nombre de un icono o la ruta de una imagen
notification-param-urgency = Cuánto importa
notification-label-arrived = Llegó
notification-label-summary = Título
notification-label-body = Texto
notification-label-actions = Acciones
notification-label-notifications = Notificaciones
notification-label-on-screen = En pantalla
notification-label-dnd = No molestar
notification-label-because = Motivo
notification-label-until = Hasta
notification-until = hasta
notification-error-no-notification = no hay ninguna notificación { $id }
notification-error-until-state = una hora de fin activa No molestar, así que no admite otro estado que { $on }
notification-error-action = se espera KEY=LABEL o una etiqueta
notification-error-timeout = el tiempo de espera { $timeout } no es mayor que cero
notification-error-no-action = necesita una acción, es decir, un botón que pulsar
notification-error-unanswered = nadie pulsó ningún botón de la notificación

## list
notification-list = Listar las notificaciones recibidas, las más recientes primero
notification-list-help = Una que una aplicación envía como transitoria se muestra una vez y no se guarda.
notification-list-limit = Cuántas notificaciones listar
notification-list-match = Listar solo las que tengan este texto en la aplicación, el título o el texto, sin distinguir mayúsculas
notification-list-empty = No hay notificaciones.
notification-list-example-1 = listar las cinco últimas que mencionan una factura

## show
notification-show = Mostrar una notificación completa, con sus acciones

## status
notification-status = Mostrar cuántas notificaciones hay y el modo No molestar

## create
notification-create = Enviar una notificación y mostrar su ID
notification-create-help = Una crítica permanece hasta que se descarta y atraviesa No molestar salvo que los ajustes la retengan.
notification-create-timeout = Cuánto tiempo permanece, en lugar de lo que indiquen los ajustes
notification-create-example-1 = avisar de que una copia de seguridad ha terminado
notification-create-example-2 = advertir de un disco lleno

## ask
notification-ask = Enviar una notificación con botones y mostrar la clave del que se pulse
notification-ask-help = Una notificación que se cierra en su lugar, o que no se responde a tiempo, termina la orden con el estado { $status }. { $default } es la clave de un clic en la propia notificación.
notification-ask-timeout = Cuánto esperar una respuesta, en lugar de hasta que la haya
notification-ask-action = Un botón, como KEY=LABEL o solo una etiqueta
notification-ask-example-1 = mostrar yes o no
notification-ask-example-2 = esperar un minuto a que se pulse

## invoke
notification-invoke = Elegir una acción de una notificación, como al pulsar su botón
notification-invoke-help = La aplicación que la envió tiene que seguir en marcha. { $default } es un clic en la propia notificación.
notification-invoke-action = La clave de la acción, tal como la muestra show
notification-invoke-example-1 = abrir aquello de lo que trata la notificación 12

## dismiss
notification-dismiss = Cerrar notificaciones y olvidarlas

## clear
notification-clear = Cerrar todas las notificaciones y olvidarlas
notification-clear-confirm = ¿Olvidar todas las notificaciones para siempre?

## dnd
notification-dnd = Mostrar, establecer o alternar No molestar
notification-dnd-help = Mientras está activado, las notificaciones se guardan sin mostrarse.
notification-dnd-state = Si quiere que no le molesten, en lugar de mostrarlo
notification-dnd-until = Activarlo hasta una hora como 17:30 o durante un rato como 1h
notification-dnd-example-1 = activarlo, o desactivarlo si está activado
notification-dnd-example-2 = activarlo hasta las cinco y media
notification-dnd-example-3 = activarlo durante 45 minutos

## watch
notification-watch = Mostrar lo que muestra status ahora y cada vez que cambie

## incoming
notification-incoming = Mostrar cada notificación que llega
notification-incoming-help = Una que sustituye a otra también se muestra, con el mismo ID, pero ninguna que una aplicación envíe como transitoria.
