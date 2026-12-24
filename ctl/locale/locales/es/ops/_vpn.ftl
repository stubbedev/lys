### lysctl vpn

vpn-summary = Las VPN guardadas, y su activación y desactivación
vpn-service = el servicio de VPN
vpn-param-vpn = El nombre o el UUID de una VPN, tal como los muestra list
vpn-label-vpn = VPN
vpn-error-no-vpn = ninguna VPN se llama { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } VPN se llaman { $name }; nombre una de ellas por su UUID
    }

## status
vpn-status = Mostrar si hay una VPN activa, y cuál

## list
vpn-list = Listar las VPN guardadas y marcar las activas
vpn-list-empty = No hay ninguna VPN guardada.

## show
vpn-show = Mostrar una VPN guardada

## connect
vpn-connect = Activar una VPN guardada
vpn-connect-help = El escritorio pide una contraseña que no esté guardada. Se espera a un inicio de sesión en el navegador.

## disconnect
vpn-disconnect = Desactivar una VPN, que sigue guardada

## complete-sign-in
vpn-complete-sign-in = Pasar la respuesta del navegador al inicio de sesión de VPN que la espera
vpn-complete-sign-in-help = El escritorio ejecuta esto cuando un navegador se envía a una dirección globalprotectcallback: al final de un inicio de sesión.
vpn-complete-sign-in-uri = La dirección a la que se envió el navegador

## watch
vpn-watch = Mostrar el estado ahora y cada vez que cambie
