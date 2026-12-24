### lysctl tray

tray-summary = Los elementos que las aplicaciones ponen en la bandeja, y sus menús
tray-service = la bandeja
tray-gone = retirado
tray-label-menu = Menú
tray-label-entry = Entrada
tray-label-enabled = Disponible
tray-param-item = El ID o el título de un elemento, tal como los muestra list
tray-error-no-item = ningún elemento de la bandeja se llama { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } elementos de la bandeja se llaman { $name }; indique uno por su ID
    }
tray-error-no-choice = ninguna opción se llama { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } opciones se llaman { $name }; indique una por su ID
    }

## list
tray-list = Listar los elementos de la bandeja
tray-list-help = Un elemento está { $active }, { $passive } cuando su aplicación no tiene nada que comunicar, o { $attention } cuando pide atención.
tray-list-empty = La bandeja está vacía.

## activate
tray-activate = Hacer lo que hace un clic en un elemento
tray-activate-help = Qué es eso lo decide su aplicación. Un elemento que solo tiene un menú no se puede activar.

## menu
tray-menu = Listar lo que se puede elegir en el menú de un elemento
tray-menu-help = Una entrada de un submenú aparece tras los nombres de los submenús en los que está. Una aplicación puede volver a numerar sus entradas cada vez que se abre su menú.
tray-menu-empty = El menú está vacío.

## choose
tray-choose = Elegir una entrada del menú de un elemento
tray-choose-entry = El ID o la etiqueta de una entrada, tal como los muestra menu
tray-choose-example-1 = elegir una entrada por su etiqueta

## watch
tray-watch = Mostrar cada elemento ahora y cada vez que aparece, cambia o desaparece
