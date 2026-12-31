### lysctl contact

contact-summary = Los contactos y sus libretas de direcciones
contact-service = el servicio de contactos
contact-param-contact = El nombre, una dirección o el id de un contacto
contact-label-name = Nombre
contact-label-email = Correo
contact-label-phone = Teléfono
contact-label-organization = Organización
contact-label-title = Cargo
contact-label-link = Enlace
contact-label-address = Dirección
contact-label-birthday = Cumpleaños
contact-label-note = Nota
contact-label-date = Fecha
contact-label-occasion = Ocasión
contact-label-years = Años
contact-label-book = Libreta
contact-label-from = Guardada en
contact-error-none-called = ningún contacto se llama { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } contactos se llaman { $name }; nombre uno por una dirección o su id
    }
contact-error-no-book = ninguna libreta de direcciones se llama { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } libretas de direcciones se llaman { $name }; nombre una por su id
    }
contact-error-no-usual = no hay ninguna libreta para un contacto nuevo; indique una
contact-error-not-day = { $value } no es un día como 1990-03-31, o --03-31 sin su año

## list
contact-list = Listar los contactos
contact-list-help = Las tarjetas de una misma persona en varias libretas son un solo contacto.
contact-list-empty = No hay contactos.

## search
contact-search = Buscar contactos por cualquier cosa que digan sus tarjetas
contact-search-help = Las palabras se encuentran por su comienzo, también las iniciales y partes de un número, sin acentos. Primero van aquellos a quienes más se escribe.
contact-search-words = Las palabras que buscar
contact-search-empty = Ningún contacto tiene esas palabras.

## show
contact-show = Mostrar un contacto completo

## birthdays
contact-birthdays = Listar los cumpleaños y aniversarios, primero el próximo
contact-birthdays-empty = Ningún contacto tiene cumpleaños.

## new
contact-create = Añadir un contacto
contact-create-example = añadir un contacto con dirección y cumpleaños
contact-create-name = Cómo se llama el contacto
contact-create-email = Una dirección a la que escribir; puede repetirse
contact-create-phone = Un número al que llamar; puede repetirse
contact-create-organization = Dónde trabaja el contacto
contact-create-birthday = El cumpleaños, como 1990-03-31, o --03-31 sin su año
contact-create-note = Una nota sobre el contacto
contact-create-book = La libreta a la que añadir, la habitual si no se indica

## edit
contact-edit = Cambiar un contacto
contact-edit-help = Solo cambia lo que se indica. Las direcciones o los números indicados son después todos los que hay.
contact-edit-example-1 = cambiar dónde trabaja un contacto y olvidar el cumpleaños
contact-edit-example-2 = añadir una dirección a la que hay
contact-edit-book = La libreta a la que mover el contacto
contact-error-several-cards =
    { $count ->
       *[other] el contacto tiene { $count } fichas, y solo se puede mover una cada vez: muévala en la ventana de Contactos
    }

## delete
contact-delete = Eliminar un contacto
contact-delete-help = Se eliminan todas las tarjetas del contacto, también en el servidor de una cuenta.
contact-delete-confirm = ¿Eliminar { $name }?
contact-deleted = Eliminado

## import
contact-import = Añadir los contactos de un archivo .vcf
contact-import-help = El que ya existe queda como lo tiene el archivo.
contact-import-file = El archivo .vcf
contact-imported =
    { $count ->
        [one] { $count } contacto añadido
       *[other] { $count } contactos añadidos
    }

## export
contact-export = Escribir contactos en un archivo .vcf
contact-export-file = El archivo que escribir
contact-export-contacts = Los contactos que escribir, todos si no se indican
contact-exported =
    { $count ->
        [one] { $count } contacto escrito
       *[other] { $count } contactos escritos
    }

## books
contact-books = Listar las libretas de direcciones
contact-books-help = Una libreta la guarda solo lys-contacts, una carpeta de archivos .vcf o el servidor de una cuenta.

## sync
contact-sync = Sincronizar ahora las libretas de direcciones

## watch
contact-watch = Mostrar los contactos, ahora y cuando cambien
