### Network Dropdown

dropdown-network-title = Network
dropdown-network-active-connections = Active Connections
dropdown-network-active-connection = Active Connection
dropdown-network-available = Available Networks
dropdown-network-connected = Connected
dropdown-network-connecting = Connecting
dropdown-network-connect = Connect
dropdown-network-disconnect = Disconnect
dropdown-network-forget = Forget
dropdown-network-dismiss = Dismiss
dropdown-network-error = Error
dropdown-network-cancel = Cancel
dropdown-network-password-placeholder = Enter password
dropdown-network-ethernet = Ethernet
dropdown-network-wifi = Wi-Fi
dropdown-network-no-networks-title = No Networks Found
dropdown-network-no-networks-description = Make sure Wi-Fi is enabled and try scanning again
dropdown-network-no-adapter-title = No Wi-Fi Adapter
dropdown-network-no-adapter-description = No wireless adapter was detected on this system

## Security Types

dropdown-network-security-open = Open
dropdown-network-security-wep = WEP
dropdown-network-security-wpa = WPA
dropdown-network-security-wpa2 = WPA2
dropdown-network-security-wpa3 = WPA3
dropdown-network-security-enterprise = Enterprise
dropdown-network-security-saved = { $security } · Saved
dropdown-network-security-stale = { $security } · Not seen recently

## Connection Steps

dropdown-network-step-preparing = Preparing...
dropdown-network-step-configuring = Configuring...
dropdown-network-step-authenticating = Authenticating...
dropdown-network-step-obtaining-ip = Obtaining IP address...
dropdown-network-step-verifying = Verifying connection...
dropdown-network-step-searching = Searching for network...

## Connection Errors

dropdown-network-error-wrong-password = Authentication failed
dropdown-network-error-timeout = Connection timed out
dropdown-network-error-ip-config = Failed to obtain IP address
dropdown-network-error-not-found = Network not found
dropdown-network-error-generic = Connection failed

## VPN

dropdown-network-vpn = VPN
dropdown-network-vpn-connected = Connected
dropdown-network-vpn-connecting = Connecting...
dropdown-network-vpn-disconnected = Disconnected
dropdown-network-vpn-failed = Connection failed

## Credentials

dropdown-network-secret-title = Authentication required
dropdown-network-secret-submit = Submit
dropdown-network-notify-body = { $name } needs credentials to connect
dropdown-network-notify-answer = Enter credentials
dropdown-network-secret-password = Password
dropdown-network-secret-username = Username
dropdown-network-secret-pin = PIN
dropdown-network-secret-group = Group
dropdown-network-secret-domain = Domain
dropdown-network-secret-wep-key = WEP key
dropdown-network-secret-private-key = Private key
dropdown-network-secret-private-key-password = Private key password

## VPN configuration

dropdown-network-vpn-add = Add VPN
dropdown-network-vpn-edit = Edit
dropdown-network-vpn-new = New VPN
dropdown-network-vpn-name = Name
dropdown-network-vpn-type = Type
dropdown-network-vpn-save = Save
dropdown-network-vpn-delete = Delete
dropdown-network-vpn-delete-confirm = Delete { $name }?
dropdown-network-vpn-delete-confirm-detail = This cannot be undone. A private key stored here is not saved anywhere else.
dropdown-network-vpn-no-native-sign-in = signs in through the plugin
dropdown-network-vpn-import = Import a wg-quick file
dropdown-network-vpn-import-filter = WireGuard configuration
dropdown-network-vpn-import-failed = That file is not a wg-quick configuration
dropdown-network-vpn-generate-key = Generate a new key pair
dropdown-network-vpn-public-key = Public key: { $key }
dropdown-network-vpn-public-key-empty = The public key appears here once a private key is set. Hand it to whoever runs the other end.
dropdown-network-vpn-raw-hint = One key = value per line
dropdown-network-vpn-raw-hint-typed = One key = value per line, for keys this form has no box for. Already covered: { $covered }
dropdown-network-vpn-raw-hint-unknown = One key = value per line. These go to { $service } exactly as written — see that plugin's own documentation for the keys it accepts.
dropdown-network-vpn-advanced-show = Advanced keys
dropdown-network-vpn-advanced-hide = Hide advanced keys
dropdown-network-vpn-name-required = A name is required
dropdown-network-vpn-field-required = { $field } is required
dropdown-network-vpn-invalid-text = { $field } is not valid
dropdown-network-vpn-invalid-host = { $field } should be a hostname or an address, with no https:// and no path
dropdown-network-vpn-invalid-host-port = { $field } should be a host and a port, like vpn.example.com:51820
dropdown-network-vpn-invalid-ip-list = { $field } should be IP addresses, separated by commas
dropdown-network-vpn-invalid-cidr-list = { $field } should be addresses like 10.0.0.2/24, separated by commas
dropdown-network-vpn-invalid-key = { $field } should be a WireGuard key: 44 characters of base64
dropdown-network-vpn-invalid-number = { $field } should be a whole number
dropdown-network-vpn-section-interface = This machine
dropdown-network-vpn-section-addressing = Addressing
dropdown-network-vpn-section-peer = Peer
dropdown-network-vpn-field-interface = Interface
dropdown-network-vpn-field-private-key = Private key
dropdown-network-vpn-field-address = Addresses
dropdown-network-vpn-field-dns = DNS
dropdown-network-vpn-field-peer-public-key = Peer public key
dropdown-network-vpn-field-peer-endpoint = Peer endpoint
dropdown-network-vpn-field-peer-allowed-ips = Allowed IPs
dropdown-network-vpn-field-peer-preshared-key = Preshared key
dropdown-network-vpn-field-peer-keepalive = Keepalive (seconds)
dropdown-network-vpn-field-gateway = Gateway
dropdown-network-vpn-field-protocol = Protocol
dropdown-network-vpn-field-lys-shell-username = Username
dropdown-network-vpn-field-remote = Server
dropdown-network-vpn-field-username = Username
dropdown-network-vpn-field-password = Password
dropdown-network-vpn-field-ca = CA certificate

# Sections shared by the plugin forms
dropdown-network-vpn-section-gateway = Gateway
dropdown-network-vpn-section-credentials = Sign-in
dropdown-network-vpn-section-certificates = Certificates
dropdown-network-vpn-section-cipher = Encryption
dropdown-network-vpn-section-ipsec = IPsec

# Plugin fields. The id is the plugin's own key, slugified — vpnc's keys have
# spaces and capitals in them, so `IPSec gateway` becomes `ipsec-gateway`.
dropdown-network-vpn-field-cert = User certificate
dropdown-network-vpn-field-key = Private key
dropdown-network-vpn-field-cert-pass = Private key password
dropdown-network-vpn-field-connection-type = Authentication
dropdown-network-vpn-field-ipsec-gateway = Gateway
dropdown-network-vpn-field-ipsec-id = Group name
dropdown-network-vpn-field-ipsec-secret = Group password
dropdown-network-vpn-field-xauth-username = Username
dropdown-network-vpn-field-xauth-password = Password
dropdown-network-vpn-field-domain = Domain
dropdown-network-vpn-field-nat-traversal-mode = NAT traversal
dropdown-network-vpn-field-ike-dh-group = IKE DH group
dropdown-network-vpn-field-perfect-forward-secrecy = Forward secrecy
dropdown-network-vpn-field-certificate = Gateway certificate
dropdown-network-vpn-field-method = Authentication
dropdown-network-vpn-field-user = Username
dropdown-network-vpn-field-usercert = User certificate
dropdown-network-vpn-field-userkey = Private key
dropdown-network-vpn-field-right = Gateway
dropdown-network-vpn-field-leftid = Local identity
dropdown-network-vpn-field-ikev2 = IKE version
dropdown-network-vpn-field-leftxauthusername = Username
dropdown-network-vpn-field-xauthpassword = Password
dropdown-network-vpn-field-pskvalue = Pre-shared key
dropdown-network-vpn-field-ipsec-enabled = IPsec
dropdown-network-vpn-field-ipsec-psk = Pre-shared key
dropdown-network-vpn-field-ipsec-gateway-id = Gateway ID
dropdown-network-vpn-field-require-mppe = Require encryption
dropdown-network-vpn-field-ca-cert = CA certificate
dropdown-network-vpn-field-trusted-cert = Trusted certificate
dropdown-network-vpn-field-otp = One-time code
dropdown-network-vpn-field-realm = Realm
dropdown-network-vpn-field-topdomain = Top domain
dropdown-network-vpn-field-nameserver = Nameserver
dropdown-network-vpn-field-fragsize = Fragment size
dropdown-network-vpn-field-lys-shell-sso = Browser sign-in (SAML)
dropdown-network-vpn-back = Back
dropdown-network-save-title = Save to Bitwarden?
dropdown-network-save-body = { $name } connected with what you typed. Keep it in the vault's network folder to connect without asking next time.
dropdown-network-save = Save
dropdown-network-save-not-now = Not now

## Forgetting a network
dropdown-network-forget-confirm = Forget { $name }?
dropdown-network-forget-confirm-detail = Its saved password and settings are deleted. Joining it again asks for the password.
dropdown-network-error-forget = Could not forget { $name }

## Hidden networks
dropdown-network-hidden-join = Join a hidden network
dropdown-network-hidden-title = Hidden network
dropdown-network-hidden-name = Network name
dropdown-network-hidden-security = Security
dropdown-network-hidden-password = Password
dropdown-network-hidden-error-name-empty = Enter the network's name
dropdown-network-hidden-error-name-too-long = That name is too long for a network
dropdown-network-hidden-error-password = Enter the network's password
dropdown-network-scan = Scan for networks
dropdown-network-error-wifi-on = Could not turn Wi-Fi on
dropdown-network-error-wifi-off = Could not turn Wi-Fi off
dropdown-network-error-disconnect = Could not disconnect from { $name }
dropdown-network-vpn-import-error = Could not open a file
dropdown-network-vpn-error-toggle = Could not switch { $name }
dropdown-network-vpn-error-read = Could not read { $name }
dropdown-network-vpn-error-save = Could not save { $name }
dropdown-network-vpn-error-delete = Could not delete { $name }

## Enterprise sign-in

dropdown-network-enterprise-method = Authentication
dropdown-network-enterprise-phase2 = Inner authentication
dropdown-network-enterprise-identity = Identity
dropdown-network-enterprise-anonymous-identity = Anonymous identity
dropdown-network-enterprise-password = Password
dropdown-network-enterprise-client-cert = User certificate
dropdown-network-enterprise-private-key = Private key
dropdown-network-enterprise-private-key-password = Private key password
dropdown-network-enterprise-ca-cert = CA certificate
dropdown-network-enterprise-domain = Server domain
dropdown-network-enterprise-optional = Optional
dropdown-network-enterprise-browse = Choose a file
dropdown-network-enterprise-browse-filter = Certificates and keys
dropdown-network-enterprise-error-identity = Enter your identity
dropdown-network-enterprise-error-password = Enter your password
dropdown-network-enterprise-error-server = Give a CA certificate or a server domain to check the network's server against
dropdown-network-enterprise-error-domain = A server domain has no spaces
dropdown-network-enterprise-error-path = Certificate and key paths must be absolute, starting with /
dropdown-network-enterprise-error-client-cert = TLS needs your user certificate
dropdown-network-enterprise-error-private-key = TLS needs your private key
dropdown-network-enterprise-error-auth = Sign-in refused. Check your identity, password and certificates
dropdown-network-enterprise-error-browse = Could not open the file chooser
