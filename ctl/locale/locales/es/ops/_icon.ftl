### lysctl icon

icon-summary = Los iconos de la barra y los menús
icon-service = los iconos
icon-installed = instalado
icon-import-by-hand = impórtelo a mano
icon-removed = quitado
icon-opened = abierto
icon-copied = { $count ->
    [one] icono en { $directory }
   *[other] iconos en { $directory }
}
icon-every-icon-there = Todos los iconos que nombra la configuración están instalados.
icon-label-set = Conjunto
icon-label-result = Resultado
icon-label-prefix = Prefijo
icon-label-has = Qué contiene
icon-label-site = Sus iconos
icon-label-installed-by = Se instala con
icon-error-none-installed = no se instaló ningún icono: { $failures }
icon-error-name-required = { $path } es un solo archivo, y su icono necesita un nombre

## list
icon-list = Listar los iconos instalados
icon-list-help = Los iconos que coinciden con QUERY aparecen de mejor a peor coincidencia.
icon-list-query = Solo aquellos cuyo nombre coincida con esto, como en el lanzador
icon-list-set = Solo los de este conjunto
icon-list-example-1 = buscar un icono para apagar cosas
icon-list-example-2 = listar los iconos importados
icon-list-empty = No hay iconos así instalados.

## install
icon-install = Descargar iconos de un conjunto
icon-install-help = icon sets lista los conjuntos, con los sitios que muestran sus iconos.
icon-install-set = El conjunto del que descargarlos
icon-install-slug = Cómo llama el conjunto al icono
icon-install-example-1 = instalar tb-home-symbolic y tb-settings-symbolic

## import
icon-import = Instalar iconos a partir de archivos SVG propios
icon-import-help = Un icono se llama cm-NAME-symbolic. Los de un directorio reciben el nombre de sus archivos y conservan el prefijo de un conjunto.
icon-import-path = El archivo SVG o un directorio de ellos
icon-import-name = Cómo llamar al icono de un solo archivo
icon-import-example-1 = instalar cm-logo-symbolic
icon-import-example-2 = instalar todos los iconos de un directorio
icon-import-empty = No contiene archivos SVG.

## remove
icon-remove = Quitar iconos instalados
icon-remove-help = Solo los de su propio directorio: lo que trae lys se queda.
icon-remove-name = El icono, tal como lo muestra list
icon-remove-confirm = ¿Quitar { $icons }?

## export
icon-export = Copiar todos los iconos instalados a un directorio
icon-export-help = En otro equipo, icon import los toma de allí.
icon-export-directory = Dónde copiarlos; se crea si no existe

## setup
icon-setup = Instalar los iconos que trae lys

## sets
icon-sets = Listar los conjuntos de iconos de los que instalar
icon-sets-empty = No hay conjuntos de iconos.

## missing
icon-missing = Listar los iconos que nombra la configuración y que nadie instaló

## sync
icon-sync = Instalar los iconos que nombra la configuración y que nadie instaló
icon-sync-help = Para una configuración que comparten varios equipos. Los iconos importados no se pueden descargar de ningún sitio; se nombran.

## open
icon-open = Abrir el directorio de sus iconos en el gestor de archivos
