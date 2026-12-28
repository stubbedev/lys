# SSH and GnuPG

Type the passphrase of a key once, in the desktop's own dialog, and let the
keyring remember it.

## Use it for SSH keys

::: code-group

```nix [NixOS, home-manager]
services.lys-secrets.sshAgent.enable = true;
```

```ini [Packages]
# systemctl --user edit lys-secrets; keep every flag you use on the last line
[Service]
ExecStart=
ExecStart=/usr/bin/lys-secrets --ssh-agent
```

:::

Log out and in, then:

```sh
ssh-add -l   # your ~/.ssh/id_* keys are listed
```

Every `~/.ssh/id_*` with a matching `.pub` is there without `ssh-add`. The first
time a key is used, a dialog asks for its passphrase, with **Remember in the login
keyring** ticked.

::: tip In a shell that does not find the agent
```sh
export SSH_AUTH_SOCK="$XDG_RUNTIME_DIR/lys-secrets/ssh"
```

The Nix modules set this for login shells. Turn `programs.ssh.startAgent` off.
:::

### Add a key for a while, or ask at every use

```sh
ssh-add -t 1h ~/keys/deploy     # forgotten after an hour
ssh-add -c ~/keys/production    # a dialog confirms each signature
```

Keys added this way are kept in memory only. `ssh-add -x` locks the agent and
`ssh-add -X` unlocks it.

## Use it for GnuPG

::: code-group

```nix [NixOS, home-manager]
services.lys-secrets.pinentry.enable = true;
```

```text [~/.gnupg/gpg-agent.conf]
pinentry-program /usr/bin/pinentry-lys
```

:::

After editing the file by hand, run `gpgconf --kill gpg-agent`.

The dialog offers **Remember in the login keyring** when gpg-agent allows it;
untick it to forget a passphrase. A wrong one is asked again with the reason.

## Behind it

[How it works](/secrets/guide/how-it-works#ssh-agent) has the protocol, the stored
items and what locking does.
[How secrets are protected](/secrets/guide/security#ssh-agent) says how keys are
held in memory.
