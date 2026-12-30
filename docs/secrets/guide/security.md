# How secrets are protected

| Against | Protected |
| --- | --- |
| Someone with your disk or a backup | Yes, as well as your password is strong |
| Another user of the computer | Yes |
| A program you run, keyring locked | Yes |
| A program you run, keyring open | No |

To get more:

- use a strong login password;
- [lock the keyring when you step away](/secrets/guide/getting-started#lock-it-when-you-step-away);
- [ask before a program reads another's password](#confirming-reads).

```nix
services.lys-secrets.collections = {
  lockOnScreenLock = true;
  lockAfter = 30; # minutes
  confirmForeignReads = true;
};
```

## At rest

Each keyring is one file, `~/.local/share/lys-secrets/<id>.keyring`, that only you can read.

| Part | Protected with |
| --- | --- |
| Key | Argon2id over your password: 3 passes, 64 MiB, 4 threads, a random 16-byte salt |
| Labels, attributes, secrets, times | XChaCha20-Poly1305 |
| Item count, item ids, a hash of each attribute | Not encrypted, but a change is detected |

- **Attributes can be guessed.** Their hashes have no salt, so someone with the file can test
  whether `username` is `ada`. Keep secrets out of attributes.
- **The name of the keyring** is in the file name and in `aliases.json`.
- **An older copy** of the file still opens with the old password after you change it.
- **A file that was tampered with** stays locked, and the log says so.

## While unlocked

- Keys are kept in memory that is not swapped out, and are wiped on lock. When the limit for
  locked memory is too low, the log says so: raise `LimitMEMLOCK=` or encrypt your swap.
- Each secret stays encrypted in memory until a program asks for it.
- Core dumps and debugging by your other programs are blocked. Root is not.
- Labels and attributes, and passwords typed in a dialog, can stay in memory after a lock.
- A keyring stays open under a locked screen unless you
  [say otherwise](/secrets/guide/getting-started#lock-it-when-you-step-away).

## What a program can do

Any program on your session bus can do this without asking you:

| | Keyring open | Keyring locked |
| --- | --- | --- |
| Read secrets | Yes, unless [reads are confirmed](#confirming-reads) | No |
| List items | Yes | Paths only |
| Search by an attribute's value | Yes | Yes |
| Change or delete items, or the whole keyring | Yes | No |

Keep a backup of `~/.local/share/lys-secrets`. Sandboxed apps should use the Secret portal
instead.

### Confirming reads

With `collections.confirmForeignReads` (`--confirm-foreign-reads`), a program that did not
store an item has to ask you to read it. The dialog names the program, its path and the item:

| Answer | Effect |
| --- | --- |
| **Deny** | Nothing is read |
| **Allow** | The program may read the item until it disconnects or the keyring locks |
| **Always allow** | The program may read it from then on, across restarts |

It stops a careless program, not a determined one:

- Every script that one interpreter runs counts as one program: allowing `python3` allows all
  of them.
- A program running as you can alter one that is allowed.
- An allowed program can pass a secret on. `lys-accounts` gives the passwords of your accounts
  to [Mail, Calendar and Contacts](/accounts/#which-programs-get-them) alone.
- An item without a known owner goes to its first reader without a dialog.
- Labels and attributes stay readable, and the `bitwarden` keyring is not covered.

## Login password

[Login](/login/) hands your password to Secrets over a socket that only you can open. Any
program running as you can try passwords there, each at the cost of one key derivation.
Passwords typed in a dialog cross your session bus.

## SSH and GnuPG

- Any program running as you can sign with a key the agent lists, as with every SSH agent.
  Have a dialog confirm each use:

  ```sh
  ssh-add -c ~/keys/production
  ```

- Opened keys are kept in locked memory. RSA and ECDSA keys are copied outside of it for each
  signature.
- Passphrases cross your session bus and are never logged.

## Bitwarden vault

| What | Where |
| --- | --- |
| Master password | Never stored, and never sent to the server: only a hash of the key made from it is |
| Server, email, client id | `~/.local/state/lys-secrets/bitwarden/session.json` |
| Refresh token or API key | Your default keyring |
| Vault keys and items | Memory only, until the vault locks |

- Whoever reads the token from an open keyring can download your vault, still encrypted under
  the master password.
- A program running as you can read the fields of an open vault. Items with a master password
  reprompt ask for it first.
- The memory of an open vault is not locked, so it can reach your swap.
- Servers are reached over `https://`; `http://` works for `localhost` alone.
- A server that asks for a weak key derivation is refused.

**Signing out does not revoke the session.** Bitwarden's and Vaultwarden's servers have no way
to do so. If a token may have leaked, use "Deauthorize sessions" on Bitwarden's site; an API
key works until you rotate it.
