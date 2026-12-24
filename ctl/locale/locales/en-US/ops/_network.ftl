### lysctl network

network-summary = How the computer is connected, and the saved connections
network-param-connection = The name or the UUID of a connection, as list shows them
network-after-sign-in = after a sign-in
network-label-internet = Internet
network-label-over = Over
network-label-wired = Wired
network-label-wifi = Wi-Fi
network-label-gateway = Gateway
network-label-dns = DNS
network-error-no-connection = no connection is called { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } connections are called { $name }; name one of them by its UUID
    }
network-error-no-radio = this computer has no radio to turn off

## status
network-status = Show what the computer is connected to

## airplane
network-airplane = Print whether airplane mode is on, or turn it on or off
network-airplane-help = Airplane mode turns off every radio, Wi-Fi and Bluetooth among them. Without STATE it is printed.
network-airplane-state = Turn it on or off, or switch between the two

## list
network-list = List the saved connections and mark those that are up
network-list-empty = No connection is saved.

## show
network-show = Show a saved connection

## connect
network-connect = Bring a saved connection up
network-connect-help = The desktop asks for a password that is not saved. A new Wi-Fi network is joined with wifi connect.

## disconnect
network-disconnect = Take a connection down, which stays saved

## autoconnect
network-autoconnect = Print or set whether a connection comes up by itself
network-autoconnect-help = Without STATE it is printed.
network-autoconnect-state = Let it come up by itself or not, or switch between the two

## proxy
network-proxy = Print or set how a connection finds its proxy
network-proxy-help = PROXY is { $none }, { $auto }, which asks the network, or the address of a PAC file. Without it the proxy is printed. A change applies the next time the connection comes up.
network-proxy-proxy = What to use from now on
network-proxy-none = Connect directly
network-proxy-auto = Ask the network

## forget
network-forget = Delete a saved connection and its password
network-forget-confirm = Forget the connection { $name } and its password?
network-forgot = forgot { $name }

## watch
network-watch = Print the status now and whenever it changes
