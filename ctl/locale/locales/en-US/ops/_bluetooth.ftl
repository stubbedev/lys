### lysctl bluetooth

bluetooth-summary = The Bluetooth adapter and the devices around it
bluetooth-connected = connected
bluetooth-paired = paired
bluetooth-new = new
bluetooth-scanning = scanning
bluetooth-label-battery = Battery
bluetooth-label-trusted = Trusted
bluetooth-label-signal = Signal
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Connected
bluetooth-label-discoverable = Discoverable
bluetooth-label-scanning = Scanning
bluetooth-param-device = The name or the address of a device, as list shows them
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, which does not give its name ({ $details })
bluetooth-identity-renamed = { $name }, which calls itself { $itself } ({ $details })
bluetooth-error-no-device = no device is called { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } devices are called { $name }; name one of them by its address
    }
bluetooth-error-no-adapter = this computer has no Bluetooth adapter
bluetooth-error-off = it is off; bluetooth power turns it on
bluetooth-error-gone = the device { $address } is gone

## status
bluetooth-status = Show the adapter and what is connected

## watch
bluetooth-watch = Print the status now and whenever it changes

## power
bluetooth-power = Print whether Bluetooth is on, or turn it on or off
bluetooth-power-help = Without STATE the power is printed.
bluetooth-power-state = Turn it on or off, or switch between the two

## discoverable
bluetooth-discoverable = Print or set whether other devices can find this computer
bluetooth-discoverable-help = Without STATE it is printed. The adapter turns it off by itself after a while.
bluetooth-discoverable-state = Let them find it or not, or switch between the two

## name
bluetooth-name = Print or set the name other devices see
bluetooth-name-help = Without NAME the name is printed.
bluetooth-name-name = What to call this computer

## list
bluetooth-list = List the devices and mark the connected ones
bluetooth-list-help = The devices are those that were paired and those heard of late; scan listens for more.
bluetooth-list-empty = There are no devices.

## scan
bluetooth-scan = Listen for devices and list them
bluetooth-scan-help = A device tells of itself only while it is on and ready to pair.
bluetooth-scan-for = How long to listen, at most { $longest }
bluetooth-scan-empty = No device was heard.
bluetooth-error-scan-time = { $time } is not a time to listen for, which is at most { $longest }

## show
bluetooth-show = Show a device, its battery and its signal

## connect
bluetooth-connect = Connect a device, pairing it first if it is new
bluetooth-connect-help = The desktop asks for the code when pairing needs one. A device that was never paired has to be ready to pair and heard by scan just before.
bluetooth-consent-connect = Connect { $device }? It is paired, but not trusted.
bluetooth-consent-pair = Pair with { $device }? From then on it connects without asking, and a keyboard or a mouse controls this computer.

## disconnect
bluetooth-disconnect = Disconnect a device, which stays paired

## forget
bluetooth-forget = Remove a device and its pairing
bluetooth-forget-help = To use the device again it has to be paired again.
bluetooth-forget-confirm = Forget { $device } and its pairing?
bluetooth-forgot = forgot { $device }

## trust
bluetooth-trust = Print or set whether a device connects without asking
bluetooth-trust-help = Without STATE it is printed.
bluetooth-trust-state = Trust it or not, or switch between the two

## rename
bluetooth-rename = Give a device a name of your own
bluetooth-rename-name = What to call it
