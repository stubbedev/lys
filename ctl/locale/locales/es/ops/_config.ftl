### lysctl config

config-summary = Los ajustes del escritorio
config-service = la configuración
config-param-path = El ajuste o la sección
config-label-setting = Ajuste
config-label-value = Valor
config-label-set-by = Fijado por
config-label-section = Sección
config-label-what-it-is = Qué es
config-not-overridden = no sobrescrito
config-dropped = descartado
config-every-override = Todas las sobrescrituras
config-error-no-section = ninguna sección se llama { $name }
config-error-not-set = { $path } no está fijado
config-error-no-default = { $path } no tiene valor predeterminado

## list
config-list = Listar los ajustes con sus valores y su origen
config-list-help = Un ajuste está como lo trae el escritorio ({ $default }), fijado por el archivo de configuración ({ $config }) o sobrescrito encima de este ({ $runtime }). Las claves de API y los valores de cabecera de un proveedor de IA se ocultan.
config-list-under = Solo los ajustes de esta sección
config-list-empty = No hay ajustes de ese tipo.

## get
config-get = Mostrar el valor de un ajuste o de una sección entera
config-get-help = Lo que muestra, config set lo vuelve a aceptar.
config-get-example-1 = mostrar dónde está la barra
config-get-example-2 = mostrar todos los ajustes del reloj

## set
config-set = Sobrescribir un ajuste encima del archivo de configuración
config-set-help = Un ajuste de texto toma el valor tal cual y cualquier otro lo lee como YAML. Un shell en marcha lo aplica al instante.
config-set-value = El valor, tal como lo muestra get
config-set-example-1 = mover la barra
config-set-example-2 = fijar la sección que contiene la entrada estándar

## reset
config-reset = Descartar la sobrescritura de un ajuste
config-reset-help = Vuelve a valer lo que dice el archivo de configuración o, si no, el valor predeterminado.
config-reset-path = El ajuste

## reset-all
config-reset-all = Descartar todas las sobrescrituras
config-reset-all-help = El archivo de configuración queda como está.
config-reset-all-confirm = ¿Descartar todos los ajustes cambiados fuera del archivo de configuración?

## sections
config-sections = Listar las secciones en las que están los ajustes
config-sections-empty = No hay secciones.

## default
config-default = Mostrar el valor de un ajuste mientras no esté fijado
config-default-help = Sin PATH son todos los ajustes, como un archivo de configuración que no cambia nada.
config-default-example-1 = mostrar dónde está la barra mientras no se mueva
config-default-example-2 = guardar todos los ajustes con su valor predeterminado en un archivo

## schema
config-schema = Mostrar el esquema JSON del archivo de configuración
config-schema-help = Un editor comprueba y completa el archivo con él. El shell guarda una copia junto al archivo, como schema.json.
