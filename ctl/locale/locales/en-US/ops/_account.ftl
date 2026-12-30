### lysctl account

account-summary = The accounts of the mail, the calendars and the contacts
account-service = the accounts service
account-label-provider = Provider
account-label-services = Used for
account-label-imap = Incoming server
account-label-smtp = Outgoing server
account-label-caldav = Calendars
account-label-carddav = Contacts
account-label-synced = Last synced
account-label-client = Client id
account-label-guide = Guide
account-param-service = The service
account-param-password = The password of the account
account-empty = No account is set up.

## list
account-list = List the accounts and how their services do

## show
account-show = Show an account with its servers

## add
account-add = Add an account by its address
account-add-help = Its servers are looked for, and only those that are not found have to be given. An account of Google or Microsoft 365 needs no password: sign in to it with sign-in afterwards.
account-add-example = set up mail and calendars and ask for the password
account-add-address = The mail address
account-add-name = What to call the account, its address unless given
account-add-person = Your name, as those you write to see it
account-add-service = What the account is used for, as often as needed; mail unless given
account-add-mail-server = The { $protocol } server, as HOST or HOST:PORT; the port of STARTTLS chooses it
account-add-dav-server = The https address of the { $protocol } server
account-add-username = The user name on the servers, the address unless given
account-added = added
account-added-sign-in = added; sign-in signs in to it
account-error-no-server = no { $protocol } server was found for { $address }; give it with { $flag }
account-error-no-password = this account needs its password: { $flag }
account-error-bad-server = { $value } is neither HOST nor HOST:PORT
account-error-bad-name = { $name } has no letters a to z or digits
account-error-taken = there is an account with the id { $name } already

## remove
account-remove = Forget an account with its passwords and its sign-in
account-remove-confirm = Forget the account { $name } with its passwords?
account-removed = forgotten

## use
account-use = Turn a service of an account on or off
account-use-help = A server that is missing for it is looked for. If the sign-in does not allow the service yet, the next sign-in asks for it.
account-use-state = Whether the account is used for it

## password
account-password = Change the password of an account
account-password-service = Only for this service, which has a password of its own then
account-password-kept = password kept

## sign-in
account-sign-in = Begin to sign in to an account in a browser
account-sign-in-help = It prints the address of the page to sign in on. The services of the account connect once that is done there; list shows how they do.

## sync
account-sync = Sync an account now
account-sync-help = It returns once the services of the account have begun to look, not once they are done; list shows how they do.
account-syncing = looking for what changed

## clients
account-clients = List the OAuth clients that accounts sign in through
account-clients-empty = No provider is signed in to this way.

## set-client
account-set-client = Set the OAuth client of a provider
account-set-client-help = lys has no client of its own. clients shows the guide on getting one.
account-set-client-provider = The provider, as clients shows it
account-set-client-id = The client id
account-set-client-secret = The client secret, when the provider gives one

## watch
account-watch = Print the accounts and how they do, now and when that changes
