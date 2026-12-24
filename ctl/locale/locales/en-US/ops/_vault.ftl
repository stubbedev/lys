### lysctl vault

vault-summary = The Bitwarden vault
vault-service = the vault
vault-now = now
vault-the-vault = The vault
vault-locked = locked
vault-label-items = Items
vault-label-synced = Synced
vault-label-syncing = Syncing
vault-label-error = Error
vault-label-username = Username
vault-label-fields = Fields
vault-error-no-field = { $name } has no field to print
vault-error-no-item = no item is called { $name }
vault-error-several-items =
    { $count ->
       *[other] { $count } items are called { $name }; name one of them by its ID
    }
vault-error-reprompt = give the master password

## status
vault-status = Show whether the vault is open, and for which account

## list
vault-list = List the vault's items, without what they hold
vault-list-query = Only those with these words in the name, username, folder or addresses
vault-list-empty = No items were found.

## get
vault-get = Print one field of an item
vault-get-help = Without FIELD it is the item's first, which is the password of a login.
vault-get-item = The name or the ID of an item, as list shows them
vault-get-field = What to print of it
vault-get-password = The master password, for an item that asks for it
vault-get-example-1 = print the code of this moment
vault-get-example-2 = ask for the master password, which a guarded item needs

## lock
vault-lock = Lock the vault

## sync
vault-sync = Fetch the open vault from its server again
