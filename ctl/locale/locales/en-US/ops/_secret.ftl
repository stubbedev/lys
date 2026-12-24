### lysctl secret

secret-summary = The passwords and keys in the keyring
secret-service = the keyring
secret-locked = locked
secret-unlocked = unlocked
secret-kept = kept
secret-deleted = deleted
secret-label-label = Label
secret-label-attributes = Attributes
secret-label-secrets = Secrets
secret-param-item = The label or the path of a secret, as list shows them
secret-error-no-collection = no collection is called { $name }
secret-error-no-secret = no secret is called { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } secrets are called { $name }; name one of them by its path
    }
secret-error-not-text = the secret is not text, which is all that JSON holds
secret-error-not-attribute = { $name } is not NAME=VALUE
secret-error-not-path = { $name } is not a path in the keyring
secret-error-empty-label = the label is empty

## list
secret-list = List the secrets, without what they hold
secret-list-help = The secrets of a locked collection show nothing but their path.
secret-list-query = Only those whose label, path or attributes contain this
secret-list-collection = Only those of a collection, by its label or path
secret-list-empty = No secrets were found in the unlocked collections.

## get
secret-get = Print what a secret holds
secret-get-help = A locked keyring is unlocked first, which asks for its password.

## set
secret-set = Keep a secret in the keyring
secret-set-help = A secret with the same attributes is replaced. Without any attribute, the label tells the secrets apart.
secret-set-label = What to call the secret
secret-set-value = What it holds
secret-set-attribute = A NAME=VALUE to find it by, as often as needed
secret-set-example-1 = ask for the password and keep it
secret-set-example-2 = keep it where programs look for that attribute

## remove
secret-remove = Delete a secret from the keyring
secret-remove-confirm = Delete the secret { $name } for good?

## collections
secret-collections = List the collections that hold the secrets
secret-collections-empty = There are no collections.
