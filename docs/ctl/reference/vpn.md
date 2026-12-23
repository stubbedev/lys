---
title: vpn
outline: 2
---

<div v-pre>

# lysctl vpn

The saved VPNs, and bringing them up and down.

## status

Show whether a VPN is up, and which. It changes nothing.

```sh
lysctl vpn status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `state` | string |
| `active` | array of objects |
| `active[].name` | string |
| `active[].uuid` | string |
| `active[].kind` | string |
| `active[].network` | string, left out when empty |
| `active[].state` | string |
| `active[].autoconnect` | boolean |

## list

List the saved VPNs and mark those that are up. It changes nothing.

```sh
lysctl vpn list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].uuid` | string |
| `[].kind` | string |
| `[].network` | string, left out when empty |
| `[].state` | string |
| `[].autoconnect` | boolean |

## show

Show a saved VPN. It changes nothing.

```sh
lysctl vpn show VPN [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `VPN` | The name or the UUID of a VPN, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## connect

Bring a saved VPN up. It changes what can be changed back.

```sh
lysctl vpn connect VPN [OPTION]...
```

The desktop asks for a password that is not saved. A sign-in in the browser is waited for.

| Argument | Meaning |
| --- | --- |
| `VPN` | The name or the UUID of a VPN, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## disconnect

Take a VPN down, which stays saved. It changes what can be changed back.

```sh
lysctl vpn disconnect VPN [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `VPN` | The name or the UUID of a VPN, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## complete-sign-in

Hand the browser's answer to the VPN sign-in that waits for it. It changes what can be changed back.

```sh
lysctl vpn complete-sign-in URI [OPTION]...
```

The desktop runs this when a browser is sent to a globalprotectcallback: address at the end of a sign-in.

| Argument | Meaning |
| --- | --- |
| `URI` | The address the browser was sent to |

With `--json` it prints an empty object.

## watch

Print the status now and whenever it changes. It changes nothing.

```sh
lysctl vpn watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `state` | string |
| `active` | array of objects |
| `active[].name` | string |
| `active[].uuid` | string |
| `active[].kind` | string |
| `active[].network` | string, left out when empty |
| `active[].state` | string |
| `active[].autoconnect` | boolean |

</div>
