### lysctl vpn

vpn-summary = The saved VPNs, and bringing them up and down
vpn-service = the VPN service
vpn-param-vpn = The name or the UUID of a VPN, as list shows them
vpn-label-vpn = VPN
vpn-error-no-vpn = no VPN is called { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } VPNs are called { $name }; name one of them by its UUID
    }

## status
vpn-status = Show whether a VPN is up, and which

## list
vpn-list = List the saved VPNs and mark those that are up
vpn-list-empty = No VPN is saved.

## show
vpn-show = Show a saved VPN

## connect
vpn-connect = Bring a saved VPN up
vpn-connect-help = The desktop asks for a password that is not saved. A sign-in in the browser is waited for.

## disconnect
vpn-disconnect = Take a VPN down, which stays saved

## complete-sign-in
vpn-complete-sign-in = Hand the browser's answer to the VPN sign-in that waits for it
vpn-complete-sign-in-help = The desktop runs this when a browser is sent to a globalprotectcallback: address at the end of a sign-in.
vpn-complete-sign-in-uri = The address the browser was sent to

## watch
vpn-watch = Print the status now and whenever it changes
