### lysctl file

file-summary = La papelera, las unidades, las ubicaciones de red y la búsqueda de archivos
file-service-drives = el servicio de unidades
file-location-help = Una ubicación es una ruta, o algo como sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ o mtp://1-3/ para lo que está en otro sitio.
file-param-password = La contraseña del servidor, en lugar de la que guardó el gestor de archivos
file-param-file-or-folder = Un archivo o una carpeta
file-param-drive = El nombre de una unidad, su dispositivo o dónde está montada
file-label-drive = Unidad
file-label-mounted-at = Montada en
file-label-target = Destino
file-label-from = Origen
file-label-trashed = En la papelera desde
file-transferred = { $count ->
    [one] { $count } archivo a { $to }
   *[other] { $count } archivos a { $to }
}
file-skipped = { $count ->
    [one] { $count } omitido
   *[other] { $count } omitidos
}
file-written = { $size } en { $path }
file-deleted = { $count ->
    [one] { $count } archivo eliminado
   *[other] { $count } archivos eliminados
}
file-error-no-location = { $value } no es una ubicación
file-error-find = buscar { $value }
file-error-part = leer una parte desde 0 y de hasta { $longest } bytes
file-error-too-long = quedan más de { $longest } bytes; lea una parte de esa longitud
file-error-is-folder = { $path } es una carpeta
file-error-read = leer { $path }
file-error-not-regular = { $path } no es un archivo con contenido propio
file-error-not-folder = { $path } no es una carpeta
file-error-no-home = no hay carpeta personal
file-error-connect = conectar con { $server }
file-error-auth = { $detail }; indique la contraseña o deje que el gestor de archivos la guarde
file-error-host-key = { $detail }; conéctese primero con el gestor de archivos para confiar en él
file-error-certificate = { $detail }; conéctese en su lugar con el gestor de archivos para confiar en él
file-error-limit = el límite { $limit } no está entre 1 y { $longest }
file-error-no-drive = ninguna unidad se llama { $name }
file-error-several-drives = { $count ->
    [one] { $count } unidades se llaman { $name }; nombre una de ellas por su dispositivo
   *[other] { $count } unidades se llaman { $name }; nombre una de ellas por su dispositivo
}
file-error-encrypted = { $drive } está cifrada; indique su frase de contraseña
file-error-not-removable = { $drive } no es una unidad que se pueda desconectar; file unmount la desmonta
file-error-no-shell = el shell, que llega a { $drive }, no está en marcha
file-error-drive-gone = { $drive } ya no está
file-error-busy = { $detail } por { $holders }
file-error-no-trashed = ningún archivo de la papelera se llama { $name }
file-error-several-trashed = { $count ->
    [one] { $count } archivos de la papelera se llaman { $name }; nombre uno de ellos por su nombre en la papelera
   *[other] { $count } archivos de la papelera se llaman { $name }; nombre uno de ellos por su nombre en la papelera
}
file-error-holds-unreachable = { $location } contiene archivos a los que no se debe llegar
file-error-trash-unreachable = la papelera contiene archivos a los que no se debe llegar

## search
file-search = Buscar archivos por las palabras de sus nombres
file-search-help = La mejor coincidencia va primero, y los archivos usados recientemente antes que el resto. Se omiten las cachés, los resultados de compilación y las demás unidades.
file-search-word = Una parte del nombre, en mayúsculas o minúsculas
file-search-in = La carpeta donde buscar; si no se indica, la carpeta personal
file-search-limit = El número máximo de archivos que listar
file-search-hidden = Buscar también entre los archivos ocultos
file-search-empty = Ningún archivo se llama así.
file-search-example-1 = buscar los nombres que tienen ambas palabras

## open
file-open = Abrir archivos o enlaces con la aplicación que les corresponde
file-open-help = app default indica qué aplicación es, y app openers qué otras hay.
file-open-target = Un archivo o un enlace
file-open-app = El ID o el nombre de la aplicación que usar
file-open-example-1 = abrir una imagen con otra aplicación

## reveal
file-reveal = Mostrar archivos seleccionados en el gestor de archivos

## list
file-list = Listar una carpeta, también en un servidor o un teléfono
file-list-help = ls hace lo mismo con una carpeta de este equipo. { file-location-help }
file-list-location = La carpeta que listar
file-list-empty = La carpeta está vacía.
file-list-example-1 = listar una carpeta de un servidor
file-list-example-2 = iniciar sesión con la contraseña de un archivo

## read
file-read = Mostrar un archivo, también en un servidor o un teléfono
file-read-help = cat hace lo mismo con un archivo de este equipo. { ctl-content-help } De un archivo de más de { $mebibytes } MiB se lee una parte, que indican un desplazamiento y una longitud; copy lo toma entero. { file-location-help }
file-read-location = El archivo que leer
file-read-offset = Cuántos bytes saltar
file-read-length = El máximo de bytes que leer; si no se indica, todo lo que queda
file-read-example-1 = mostrar un archivo de un servidor
file-read-example-2 = mostrar una parte de un archivo

## write
file-write = Escribir un texto en un archivo
file-write-help = Sustituye de una vez todo lo que contenía el archivo: quien lo lea obtiene el texto antiguo o el nuevo. Se crean las carpetas que hagan falta.
file-write-text = Lo que escribir
file-write-path = El archivo que escribir
file-write-confirm = ¿Escribir { $size } en { $path }, en lugar de lo que contiene?
file-write-example-1 = escribir lo que contiene otro archivo

## copy and move
file-transfer-to = La carpeta donde ponerlos
file-transfer-existing = Qué hacer cuando un nombre ya existe
file-transfer-confirm = ¿Sustituir lo que tiene el mismo nombre en { $to }?
file-transfer-example-1 = enviar un archivo a un servidor
file-transfer-example-2 = traer las fotos de un teléfono
file-copy = Copiar archivos a o desde un servidor, un teléfono o una unidad
file-copy-help = cp hace lo mismo entre dos carpetas de este equipo. No se sobrescribe nada de lo que ya hay salvo que deba sustituirse lo existente. { file-location-help }
file-move = Mover archivos a o desde un servidor, un teléfono o una unidad
file-move-help = mv hace lo mismo entre dos carpetas de este equipo. Lo que no se puede renombrar se copia entero antes de borrar el original. No se sobrescribe nada de lo que ya hay salvo que deba sustituirse lo existente. { file-location-help }

## trash
file-trash = Mover archivos a la papelera
file-trash-help = Cada uno va a la papelera de la unidad en la que está, y restore lo devuelve.

## list-trash
file-list-trash = Listar lo que hay en la papelera de cada unidad
file-list-trash-empty = La papelera está vacía.

## restore
file-restore = Devolver archivos de la papelera a donde estaban
file-restore-help = No se sobrescribe nada de lo que haya allí ahora.
file-restore-file = Su nombre en la papelera, tal como lo muestra list-trash, o la ruta que tenía

## empty-trash
file-empty-trash = Eliminar para siempre todo lo que hay en la papelera
file-empty-trash-confirm = ¿Eliminar para siempre todo lo que hay en la papelera?

## list-drives
file-list-drives = Listar las unidades y los teléfonos y marcar los montados
file-list-drives-empty = No hay ninguna unidad conectada.

## mount
file-mount = Montar una unidad y desbloquearla si está cifrada
file-mount-passphrase = Lo que desbloquea una unidad cifrada
file-mount-example-1 = montar una unidad por su nombre
file-mount-example-2 = pedir la frase de contraseña y montar una unidad cifrada

## unmount
file-unmount = Desmontar una unidad, que sigue conectada

## eject
file-eject = Desmontar una unidad y apagarla para desconectarla

## watch
file-watch = Mostrar cada unidad ahora y cuando se conecte, se monte o desaparezca
