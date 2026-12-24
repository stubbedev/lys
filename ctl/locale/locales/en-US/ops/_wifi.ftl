### lysctl wifi

wifi-summary = The wireless networks around the computer and the saved ones
wifi-connected = connected
wifi-saved = saved
wifi-new = new
wifi-label-network = Network
wifi-label-signal = Signal
wifi-label-security = Security
wifi-label-wifi = Wi-Fi
wifi-error-no-wifi = this computer has no Wi-Fi
wifi-error-off = Wi-Fi is off; wifi power turns it on
wifi-error-not-in-range = the network is not in range: { $name }
wifi-error-passphrase-needed = a secured network needs a password: { $name }; give the passphrase
wifi-error-open = an open network takes no password: { $name }
wifi-error-enterprise-sign-in = an unsaved enterprise network signs in with EAP settings: { $name }; join it from the network menu
wifi-error-enterprise-password = an enterprise network signs in with EAP settings, not a password alone: { $name }; join it from the network menu
wifi-error-security-not-hidden = only a hidden network does not tell how it is secured; say that it is hidden, or leave the security out
wifi-error-no-saved-network = no saved network is called { $name }

## status
wifi-status = Show whether Wi-Fi is on and the network it is on

## watch
wifi-watch = Print the status now and when Wi-Fi changes network
wifi-watch-help = A signal that only gets stronger or weaker prints nothing.

## power
wifi-power = Print whether Wi-Fi is on, or turn it on or off
wifi-power-help = Without STATE the power is printed.
wifi-power-state = Turn it on or off, or switch between the two

## list
wifi-list = List the networks in range and the saved ones
wifi-list-help = The networks in range are those heard of late; scan listens anew.
wifi-list-empty = There are no networks.

## scan
wifi-scan = Listen for networks and list those in range
wifi-scan-empty = No network is in range.

## connect
wifi-connect = Connect to a network
wifi-connect-help = A saved network needs no passphrase; one that is given replaces the saved one. A network that signs in with an account is joined first from the network menu, and by name after that.
wifi-connect-example-1 = join a network, asking for its passphrase
wifi-connect-example-2 = join a network that hides its name with the passphrase in a file
wifi-connect-network = The name of the network
wifi-connect-passphrase = The passphrase of the network
wifi-connect-hidden = Look for a network that hides its name
wifi-connect-security = How a hidden network is secured, { $default } when it has a passphrase

## disconnect
wifi-disconnect = Leave the network, which stays saved
wifi-disconnected = disconnected

## forget
wifi-forget = Delete a saved network and its passphrase
wifi-forget-network = The name of a saved network
wifi-forget-confirm = Forget the network { $name } and its passphrase?
wifi-forgot = forgot { $name }
