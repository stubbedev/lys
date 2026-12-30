# Development

```sh
nix develop .#secrets                 # Go, linters, dbus and the clients tested against
just in secrets check                 # vet, lint, test, race, build
just checks secrets-package secrets-hm-module secrets-nixos-module
```

| Package | Contents |
| --- | --- |
| `client` | Secret Service client: look up, store, delete and browse |
| `vault` | The `dev.stubbe.lys.Vault1` contract, daemon and client |
| `control` | The unlock socket that Login uses |
| `transport`, `secretbus` | The transports and D-Bus interfaces of the Secret Service |
| `secretstest` | The real service on a test bus, with scripted prompts |
| `internal/` | The keyring files, prompts, SSH agent, pinentry and Bitwarden client |

The tests run the service against `secret-tool`, python-secretstorage, Chromium and git's
libsecret helper. [Developing lys](/development/) has the rest.
