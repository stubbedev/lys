# System services

## pipewire

`pipewire` is a ScreenCast video producer: a client-node exported over
PipeWire's native protocol, in Go, without libpipewire. The producer drives its
own graph; a cycle runs when the source has a frame, stamped with header,
transform and damage metas.

```go
package main

import (
	"log"

	"github.com/stubbedev/lys/lib/pipewire"
)

type gray struct{}

func (gray) Fill(dst []byte) ([]pipewire.Rect, bool) {
	for i := range dst {
		dst[i] = 0x80
	}
	return nil, true
}

func main() {
	p, err := pipewire.Start(pipewire.Config{
		Application: "example",
		Name:        "example-screen",
		Width:       640,
		Height:      480,
		Stride:      640 * 4,
		Format:      pipewire.VideoBGRx,
		FPS:         30,
		Source:      gray{},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	log.Printf("node %d", p.NodeID())
	<-p.Done()
	if err := p.Err(); err != nil {
		log.Fatal(err)
	}
}
```

`Start` returns once the server registered the node, so a consumer can link to
`NodeID`.

`Config`:

| Field | Effect |
| --- | --- |
| `Application` | Client `application.name`. Required |
| `Name` | Node name consumers link to. Required |
| `Width`, `Height`, `Stride`, `Format` | Frame geometry and `VideoFormat` |
| `FPS` | Maximum frame rate, advertised and paced; frames go out when the source has one. Required |
| `Transform` | Constant `spa_meta_videotransform` value (the output's transform; 0 for a window) |
| `Source` | Fills frames |
| `Cursor` | Optional; carries the pointer as `SPA_META_Cursor` metadata instead of in the frame |

A `Source.Fill` copies one frame and returns the damage (nil is the whole frame);
returning false skips the cycle. Optional interfaces:

| Interface | Effect |
| --- | --- |
| `DmabufSource` | Fills GPU buffers in place. Its modifier's format is offered first; consumers of the plain format get shared memory through `Fill` |
| `DmabufPreparer` | Starts filling the next cycle's dmabuf early (`PrepareDmabuf`) |
| `FrameNotifier` | Signals when a GPU frame is ready instead of being polled |
| `Resizable` | Frames change size; the producer renegotiates and holds frames until the consumer follows |
| `Restarter` | Told when the consumer's buffers are replaced, so the next fill produces a frame |

## eis

`eis` is an EIS server, the receiving end of libei. A portal's `ConnectToEIS`
hands the app one end of a socket pair.

- `Pair` makes the pair, serves a `Handler` on one end and returns a `Sender`,
  which disconnects the client when it is closed, and the client's end. `Serve`
  runs on an existing connection.
- Both advertise a named seat with a pointer and a keyboard, plus an absolute
  pointer and a touchscreen over the given `Region`s, and replay emulated input
  onto the `Handler`.
- `NewReceiver` serves a libei receiver context instead: the client binds a
  keyboard and pointer, and the caller emulates input on them.

## dbusx

`dbusx` is shared D-Bus plumbing on the [patched godbus](/lib/third-party/godbus).
Import that copy, not upstream: `dbusx` takes its `Conn`.

```go
package main

import (
	"log"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/lib/dbusx"
)

type greeter struct{}

func (greeter) Hello(name string) (string, *dbus.Error) {
	if name == "" {
		return "", dbusx.InvalidArgs("name is empty")
	}
	return "hello " + name, nil
}

func main() {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()

	release, err := dbusx.Serve(conn, dbusx.Service{
		Name:      "org.example.Greeter",
		Path:      "/org/example/Greeter",
		Interface: "org.example.Greeter",
		Methods:   greeter{},
		Properties: dbusx.Getters{
			"Version": func() any { return uint32(1) },
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	defer release()

	select {}
}
```

| Need | Use |
| --- | --- |
| One interface under a well-known name | `Serve` with a `Service` |
| Several interfaces at one path, all or nothing | `Export` with `Interface`s |
| Several services under one well-known name | `Service.Export` for each, then `Own` once |
| A well-known name alone | `Own`; `ErrNameTaken` if owned |
| Computed and writable properties | `Getters`, `Setters` |
| A property declared once for its server and its clients | `Property`, or `Plain` when its value crosses the bus as it is |
| A property that holds its value and is announced when it changes | `NewPublished`, listed in `Published`; `Set`, and `Announce` for one exported after its clients looked |
| Calling a service's interface | `NewRemote` with an `Address`, `Remote.Call`; `Ask` for a method that returns one value; `Remote.CallInteractively` where polkit may ask the user |
| A property read once, or followed | `Read`, `Follow`; `ReadAll`, `FollowAll` for several of one interface |
| Failing so that the client can tell why | `Refuse` with an error wrapping `ErrNotFound`, `ErrRefused`, `ErrCancelled`, `ErrUnavailable`, `ErrBusy`, `ErrInvalidArgs` or a `NewNamedError` |
| A signal declared once | `NewSignal`; `Signal[T]` declares, emits and decodes it |
| A signal whose arguments are not read | `NewSignal` with a `T` without fields: it decodes whatever the signal carries |
| Methods run one at a time in arrival order | `Interface.Ordered` |
| Following a service that starts or restarts | `WatchOwner`, `NameOwner` |
| The process behind a name; the names the bus can start | `ProcessID`; `ActivatableNames` |
| One peer's signals, decoded | `WatchSignals` with an `On` route per signal, from `FromOwner(name)` or `FromBus()` |
| That peer's name changing owner, in order with its signals | an `OnOwnerChange` route in the same watch |
| Every name changing owner, or those in a namespace | `OnNameOwnerChanged`, narrowed by `WithArg0` or `WithArg0Namespace` |
| A name losing its owner: a peer leaving the bus | `OnNameLost` |
| A signal from every object in a path namespace | `OnUnder` |
| An object's properties changing, an object manager's objects coming and going | `PropertiesChanged`, `InterfacesAdded`, `InterfacesRemoved` |
| Every other signal of an interface, to fail on what a contract does not define | an `OnOthers` route, listed last |
| A signal channel of your own, taken off the connection | `RemoveSignal`: it closes the descriptors of what nobody read |
| Proving a descriptor sent over the bus was closed by everyone it reached | `dbustest.NewPipe`, `Pipe.RequireEveryCopyClosed` |
| Ordering a signal against a call's reply | the `dbus.Sequence` every `On` handler and `WatchOwner`'s `appeared` get, against `dbus.Call.ResponseSequence`, or against `GetAllAsOf` for the properties of an interface |
| The system or session bus, without hanging on a silent one | `DialSystem`, `DialSession` with a timeout |

A D-Bus method is an exported method whose last result is `*dbus.Error`;
`Failed` and `InvalidArgs` build common errors. Introspection is generated on
demand.

An interface's package declares each of its properties once, with the type it
has on the bus and the functions between that and its Go type:

```go
var state = dbusx.Property[State, wireState]{Name: "State", Encode: toWire, Decode: fromWire}
```

The server holds a `NewPublished(state, initial)` in `Service.Published` and
calls `Set`, which announces a value that changed after the reply to every read
of the older one, and nothing for one that did not. The client has
`Read(ctx, remote, state)` and `Follow(ctx, remote, state, handle, failed)`,
which hands over the value now, each one announced, and the one read again when
the service returns, never one older than the last. `failed` gets
`ErrNotRunning` while there is no service. A follower holds two match rules and
one goroutine, however many properties `FollowAll` gives it, and sends nothing
while the service stays.

A failure keeps its meaning over the bus. `Refuse(err)` answers under the name
of the error `err` wraps, and what `Remote.Call`, `Read` and `Follow` return
satisfies `errors.Is` with the same value:

| D-Bus name | Go value |
| --- | --- |
| `dev.stubbe.lys.Error.NotFound` | `ErrNotFound` |
| `dev.stubbe.lys.Error.Refused` | `ErrRefused` |
| `dev.stubbe.lys.Error.Cancelled` | `ErrCancelled` |
| `dev.stubbe.lys.Error.Unavailable`, and an object or interface the service does not serve | `ErrUnavailable` |
| `dev.stubbe.lys.Error.Busy` | `ErrBusy` |
| `org.freedesktop.DBus.Error.InvalidArgs` | `ErrInvalidArgs` |
| No owner on the name, or one that left without answering | `ErrNotRunning` |

Anything else is answered as `Failed`. A call starts a stopped service only when
its `Address` is `Activatable`; reading and following a property never do.

A `Signal[T]` decodes a body that starts with its arguments: a missing or
mistyped one is an error, and arguments after them are not read, since an
interface grows by appending arguments and a daemon may send more than an
older client, or its own introspection data, declares (polkitd 126's `Changed`
gained one). A `T` without fields therefore decodes any body. A package-level
`NewSignal` runs no code at import; its `T` is read on first use, which is
where a `T` that is no struct panics.

`WatchSignals` runs each route's handler in arrival order on one goroutine and
tells `failed` of a signal that does not decode. It takes signals only from its
sender; one from any other peer is dropped. `FromOwner(name)` is whoever owns the
well-known name as each signal arrives: the watch follows the name from owner to
owner, so a service that restarts keeps being heard, and it starts while nobody
owns the name yet, as before a bus-activated service's first call. A signal
carrying descriptors reaches every watch of a connection with duplicates of its
own, so several watches may route the same signal: the handler that gets it owns
them, and the watch closes those of every signal no handler gets and of the
signals still unread when it ends (`dbus.Signal.CloseFDs`, on the
[patched godbus](/lib/third-party/godbus)). The watch holds one match rule for the routes of each
interface of each object, narrowed to the member when they are of one signal and
to the first argument when they all name the same one, and removes them when its
context ends, `Watch.Stop` is called, or the connection closes
(`ErrDisconnected`). `Route.WithArg0` narrows a route to one first argument, as
for `PropertiesChanged` of one interface, and `Route.WithArg0Namespace` to a
first argument in a namespace, as the match rule's `arg0namespace` says:
`org.mpris.MediaPlayer2` takes `org.mpris.MediaPlayer2.vlc`, not
`org.mpris.MediaPlayer2x`. `OnUnder(s, namespace, …)` is `On` for the object at
`namespace` and every object below it (`path_namespace`), its handler told
which object sent the signal. `ObjectManagerInterface`'s `InterfacesAdded`
(`AddedInterfaces`) and `InterfacesRemoved` (`RemovedInterfaces`) are declared
beside `PropertiesChanged`, so an object manager's client routes them with `On`.
A `PropertiesChanged` or `InterfacesAdded` handler only borrows the
values it is handed: the descriptors among them are closed once it returns,
whether it read them or not, so a handler that keeps one duplicates it. `OnOwnerChange(name, …)` is the bus's
announcement that a name changed owner, taken from the bus whoever the watch's
sender is: a watch following `FromOwner(name)` learns there, between the old
owner's signals and the new one's, that the owner came, went or was replaced.
`OnNameOwnerChanged` is that announcement for every name, an `OwnerChange`
each, and `OnNameLost` only a name left without an owner: a released
well-known name or a peer that left the bus.
`OnOthers(iface, path, …)` takes every signal of an interface that no route
before it does, undecoded. `Dispatch` is the watch without the bus: it routes
one signal, for a caller that reads its own signal channel, and closes the
descriptors of a signal it hands to no handler. Such a caller takes its channel off
the connection with `RemoveSignal`, which closes the descriptors of the signals
still unread on it.

## pulse/native

`pulse/native` is a pure-Go client for PulseAudio's native protocol, served by
PulseAudio and by `pipewire-pulse`: server, card, sink and source introspection,
volume and mute, subscriptions, record streams, the sample cache, and playback
streams. A playback `Write` blocks until the server asks for audio, never
allocates, and `Cork` pauses it; each stream gets its own sync group.
`Close` returns once the connection's reader and event goroutines have ended,
an `OnSubscribe` handler still running included; requests fail with `ErrClosed`
from the moment it starts, so a handler querying the connection returns
promptly. Called from an `OnSubscribe` or record data handler, `Close` does not
wait for the goroutine it runs on.

`pulse/pulsetest` is a fake server speaking the same protocol. Like a real one
it drops a client's record and playback streams when the client disconnects:
they leave the stream listings and subscribers are told of the removals.

## logind

`logind` is the one client for `org.freedesktop.login1`. Every call is bounded
by the caller's context and by `CallTimeout`, and its error names the method and
the object. `Dial`, which connects to the system bus, is bounded the same way.

| Need | Use |
| --- | --- |
| The caller's session | `NewManager(conn).GetSession(ctx, logind.AutoSession)` |
| The session of a process | `Manager.GetSessionByPID` |
| Suspend, reboot, power off | `Manager.Power` with a `PowerAction` |
| Delay or block sleep, idle, shutdown, lid | `Manager.Inhibit` with an `InhibitWhat` set and an `InhibitMode` |
| Lock state | `Session.Lock`, `LockedHint`, `SetLockedHint`, `WaitLocked`, which fails on a property change it cannot read rather than wait on |
| Whether someone is at the session | `Session.Status` reads active, locked and idle in one call; `Session.FollowStatus` gives the current status, each change, and a fresh one when logind comes back, with `dbusx.ErrNotRunning` in between |
| Sessions that begin or end | `Manager.WatchSessions`, after which `AutoSession` may resolve to another session |
| Device access for a compositor | `Session.TakeControl`, `TakeDevice`, `PauseDeviceComplete`, `ReleaseDevice` |
| Backlight through logind | `Session.SetBrightness` |
| Sleep, lock, device and property signals | `Session.Watch`, which takes signals only from logind's owner, across a restart of logind; each watch owns the descriptor of a device it is told resumed |

`logind/logindtest` is a fake logind on a private bus that records every call.
The methods that have it announce something (`SetLockedHint`, `Lock`,
`PrepareForSleep`, …) report a failure with `t.Errorf` and return false, so they
are safe on any goroutine of the test, an `OnLock` hook included; the fake waits
for hooks still running before its connection closes. `OpenDisplay` and
`CloseSession` begin and end a session, `Leave` and `ComeBack` restart logind.
`AnnounceProperty` sends a `PropertiesChanged` carrying any value, for what a
client must refuse.

## polkit

`polkit` is the one client for polkitd's Authority
(`org.freedesktop.PolicyKit1`). Every call but `CheckAuthorization` is bounded
by the caller's context and by `CallTimeout`; a check may wait for a person to
authenticate, so its context alone bounds it. Errors name the action and the
subject.

```go
func mayApply(ctx context.Context, conn *net.UnixConn) (polkit.Verdict, error) {
	pidfd, err := peercred.PIDFDOf(conn)
	if err != nil {
		return 0, err
	}
	defer pidfd.Close()
	subject, err := polkit.ProcessOfPIDFD(pidfd)
	if err != nil {
		return 0, err
	}
	system, err := polkit.Dial(ctx)
	if err != nil {
		return 0, err
	}
	defer system.Close()
	r, err := polkit.NewAuthority(system).CheckAuthorization(ctx, subject, "org.example.apply", polkit.AllowUserInteraction)
	return r.Verdict(), err
}
```

| Need | Use |
| --- | --- |
| The subject for a socket peer | `ProcessOfPIDFD` with its `peercred.PIDFD`; `ProcessOf` with its `peercred.Credentials` where the kernel has no `SO_PEERPIDFD` |
| The subject for a logind session | `UnixSession` |
| Whether a subject may do something | `Authority.CheckAuthorization`, then `AuthorizationResult.Verdict`: `Authorized`, `Denied`, `Dismissed` or `Challenge` |
| An authentication agent's registration | `Authority.RegisterAuthenticationAgent`, `UnregisterAuthenticationAgent`, with `AgentInterface` |
| The registered actions | `Authority.EnumerateActions` |
| Retained authorizations | `Authority.EnumerateTemporaryAuthorizations`, `RevokeTemporaryAuthorizations`, `RevokeTemporaryAuthorizationByID` |
| polkitd's `Changed` signal, with or without the argument polkitd 126 added | `Changed`, `ChangedMatch` |

A `UnixProcess` always carries pid, start time and uid; with a pidfd, polkit 124
and later decide about that very process, and an older polkitd ignores it.
`ProcessOfPIDFD` reads the start time and then checks that the process is still
running, so the start time cannot be a later process's with the same pid. When
a check's context ends first, the check is cancelled at polkitd
(`CancelCheckAuthorization`), which takes the dialog down.

`polkit/polkittest` is a fake Authority: it answers checks with the result the
test sets, or holds them until they are cancelled, and records registrations,
checks (with the process a pidfd names) and cancels. It sends `Changed` as
polkitd 127 does, with one `uint16`; `EmitChangedAs(ChangedBare)` sends it as
polkitd up to 125 did, without arguments.

## busauth

`busauth` is how a service on the system bus names who calls it and asks polkit
whether they may. `Run` reads the caller's credentials from the bus
(`GetConnectionCredentials`) and runs the call for that `Caller`; `Polkit` is
the `Authorizer` that checks an action for it, letting it authenticate; a
polkit refusal is a `dbusx.ErrRefused`; and `Answer` runs a method for its caller
within a timeout and answers with what `dbusx.Refuse` makes of its error.
lys-power and lys-users use it.

Where the bus offers the caller's `ProcessFD` (dbus-broker, dbus-daemon 1.15
and later), polkit is told about the caller by that pidfd, so polkit 124 and
later decide about that very process; it is closed when the call returns.
Where the bus offers none, the caller is named by its pid and start time.
Errors say which of the two was used.

## shellbus

lys-shell serves every interface of its own under one session bus name,
`shellbus.Name` (`dev.stubbe.lys.Shell1`), each at the object its `...Path`
constant names. The package of an interface holds the rest of its contract and
exports it as a `dbusx.Address`. The shell exports all of them before it takes the
name, so a caller that finds the name finds them all: `dbusx.ErrNotRunning` is a
stopped shell, `dbusx.ErrUnavailable` a running one without that interface. A call
starts a stopped shell only through an `Activatable` address, which the dialogs,
the captures and the changes of the wallpaper have.

`shellbus/shellbustest` stands in for the shell on a test's bus: `Serve` exports
interfaces and takes the name.

## portaldialogs

`portaldialogs` is the `dev.stubbe.lys.PortalDialogs1` contract: native dialogs
lys-shell shows for the desktop-portal backend (Access, Account, AppChooser,
DynamicLauncher, GlobalShortcuts, Usb, Wallpaper preview), plus the password
prompt and administrator authentication.

| Type | Role |
| --- | --- |
| `Host` | Implemented by a shell; each call blocks until the user answers or the request is dismissed |
| `Daemon` | Serves a `Host`: `NewDaemon`, then `Export` |
| `Client` | Calls the service, bounded only by its `ctx`; `WatchAuthentication` follows an authentication through a `dbusx` watch: it hears only the running shell, fails when that shell leaves the bus or signals what the contract does not define, and leaves the connection's match rules as they were |
| `Emitter` | Sends the authentication signals |
| `Caller`, `Choice` | The request context every dialog receives |

## fdnotify

`fdnotify` is the client side of `org.freedesktop.Notifications`: its bus name
and interface (`Interface`), its object (`Path`), its methods
(`NotifyMethod`, `CloseMethod`, `CapabilitiesMethod`) and the signals the
specification has a daemon send (`ActionInvoked`, `ActivationToken`,
`NotificationClosed`).

| Function | Role |
| --- | --- |
| `Notify` | Posts a `Message` (app name, icon, summary, body, the notification it replaces, `Action` buttons, hints, timeout) on a connection the caller owns; returns the id and the sequence of the daemon's reply, after which the daemon's signals about that id are about this notification |
| `Close`, `Capabilities` | `CloseNotification` and `GetCapabilities` |
| `Message.Args` | The `Notify` argument tuple, for a caller that sends through a bus of its own |
| `ExpireTimeout` | A timeout as `expire_timeout`: zero is the daemon's default (-1), negative never expires (0), and a positive one never rounds down to 0 |

`Urgency` is the specification's urgency hint, whose zero value is normal, and
`UrgencyHint`, `ImagePathHint` and `RefHint` name the hints lys's senders give.
`ActionLooksHint` (`a{s(sa(ss))}`) gives buttons a symbolic icon and a menu of
choices in lys-shell, whose keys answer as those of buttons do; other daemons show
the plain buttons, so the button's own key must do something by itself.

Every error says what was attempted and wraps the bus's. lys-wm's toasts,
`desktopnotify`, lys-shell's portal and notification server, lys-ui's classic
transport and lys-settings' test notification all take the contract from here.

## desktopnotify

`desktopnotify` posts notifications and waits for their buttons, for lys-shell,
lys-mcp and `lysctl`. A `Notice` is what a notification says; a `Question` adds
buttons and a timeout.

| Function | Role |
| --- | --- |
| `Sender.Send`, `Sender.Offer` | Post a notice, or a question whose press the daemon answers from its `Ref`, and return its id |
| `Sender.Ask` | Posts a question and waits for its `Answer`: the id, whether a button was pressed, which, and the activation token of the press |
| `Sender.AskWhile` | `Ask` that withdraws the notification when its context ends first |
| `AskOnce`, `Notify` | `Ask` and `Send` on a session bus connection of their own |

An answer is taken from the daemon alone, for the id it gave this notification,
and only from what it said after giving it, since a daemon may hand out an id
again. A daemon that leaves ends the wait with `dbusx.ErrNotRunning`.

## wmipc

`wmipc` is the wire contract of [lys-wm's IPC socket](/wm/ipc): the socket
variable, every request kind with its params and result, every event, the error
codes and the protocol version, each declared once for lys-wm and its clients.
An `*Error` matches `ErrNotFound`, `ErrRefused` and the others by its code with
`errors.Is`. `Window`, `Device` and `Bind` are the part of `WindowDetails`,
`DeviceDetails` and `BindDetails` most clients decode.

`wmipc/wmclient` is the client. `Find` names the session's socket and `New`
takes one; each request is a method with a context and typed values.

- `Watch` streams the event kinds it is given and skips the rest undecoded;
  `WatchSnapshot` starts with the current state.
- `Capture` opens an input capture.
- `ErrNotRunning` is a request nothing listens for. A lys-wm of another
  protocol version is a `*VersionError` naming both, from every method but
  `Upgrade`, which also speaks version 1.

`wmipc/wmchord` holds the words a chord is written with in lys-wm's config: the
separator, the modifiers with the other names they go by, and the triggers of
the wheel and of buttons.

## i3ipc

`i3ipc` is the wire format of i3's IPC socket, which sway speaks too: `Write`
sends one message of a `Type`, `Read` returns the next, and `Type.IsEvent`
tells an event of a subscription from a reply. An `io.EOF` is the end between
two messages, an `io.ErrUnexpectedEOF` one inside a message.

## pam

`pam` binds libpam through purego.

- `Start(service, user, confdir, converse)` opens a `Txn`. `confdir`, if set,
  reads the service from that directory (`pam_start_confdir`) instead of
  `/etc/pam.d`.
- A `Converse` function answers each batch of `Message`s with `Reply`s or a PAM
  error code.
- `Txn` wraps `Authenticate`, `AcctMgmt`, `Chauthtok`, `Setcred`, `OpenSession`,
  `CloseSession`, `Putenv`, `Getenvlist`, `Strerror` and `End`. `Authtok`
  returns a copy of `PAM_AUTHTOK`.
- `CheckLibrary` reports whether libpam and libc load.

## userdb

`userdb` resolves users and groups through systemd's
`io.systemd.UserDatabase` Varlink interface on the multiplexer socket
(`SocketPath`, `/run/systemd/userdb/io.systemd.Multiplexer`), so every source
systemd-userdbd knows answers: the NSS bridge (and with it every
`nsswitch.conf` source), drop-in records and systemd-homed. It speaks Varlink in
pure Go.

- `Dial(ctx, path)` opens a `Conn`; `UserByName`, `UserByUID`, `GroupByName`
  and `Memberships` (the groups besides the primary one, in the database's
  order) are its calls, and `LookupUID` is one lookup on a connection of its
  own.
- Every call is bounded by `CallTimeout` (10 seconds) whatever the caller's
  context allows, and a reply is at most `MaxMessage` bytes.
- A missing socket is an error naming it, never a fallback to `/etc/passwd`. A
  Varlink error carries its name, so `errors.Is(err, userdb.NoRecordFound)`
  tells an unknown user from a failed call.
- `userdbtest` serves a fake database on a socket of the test's own.

## shacrypt

`shacrypt` is SHA-512 crypt(3), the `$6$` hash `/etc/shadow` takes, in pure Go and held to the reference vectors of Ulrich
Drepper's specification.

- `Hash(password)` hashes with `NewSetting()`: a 16-character salt from
  `crypto/rand` and the default 5000 rounds.
- `ParseSetting` reads `$6$`, an optional `rounds=N$` (clamped to
  1000–999999999, as glibc does) and the salt, cut at 16 characters, from a
  setting or a stored hash. Anything else is `ErrPrefix`, `ErrRounds` or
  `ErrSalt`.
- `Setting.Hash` hashes with that setting; `Verify` checks a password against
  a stored hash in constant time.
- `CheckHash` accepts only a whole hash as `Setting.Hash` writes it, so a
  value written to `/etc/shadow` cannot carry another field or line; anything
  else is one of the setting's errors or `ErrDigest`, and never quoted.

## appearance, portalsettings

`appearance` holds the color scheme, accent and contrast as values.
`portalsettings.Monitor` follows them, the icon theme and the fonts over the
xdg-desktop-portal Settings interface. Without a session bus every value reads
unknown. Bus and portal restarts reconnect with backoff. Only the owner of the
portal's name is heard (a `dbusx` watch), so another peer's `SettingChanged`
changes nothing, and a monitor on a shared connection (`NewOn`) removes its
match rules when closed.

## icons, icontheme

`icons` is the freedesktop icon theme spec in pure Go: `index.theme`
inheritance, directory lookup with hicolor fallback, a raster cache per name,
size and scale, and bundled [Lucide](https://lucide.dev) icons as the last tier.
A cache's first lookup lists every directory of the theme chain, sixteen at a
time, since a slow mount answers them in parallel; later lookups list nothing
until a reset. `icontheme` is its narrow form for programs that only rasterize
named icons, such as a compositor.

## i18n

`i18n` reads GNU `.mo` and `.po` catalogs with plural forms and message
contexts, and resolves locales from the environment.

## glibclocale

`glibclocale` reads glibc's compiled locale data, the locale-archive and
per-locale `LC_*` directories, without libc. `System(env)` searches where glibc
does (`LOCPATH`, NixOS's `LOCALE_ARCHIVE`, `/usr/lib/locale`); `List` replaces
`locale -a`, and `Numeric`, `Monetary` and `Time` decode a locale's categories,
with `Time.Format` covering the strftime conversions glibc's own formats use. A
missing locale or category is an error naming where it looked, never C. musl
has no compiled data, so only C and POSIX exist there. `glibclocaletest` holds
real `localedef` output for tests.

## Small helpers

| Package | Purpose |
| --- | --- |
| `clib` | `Open` dlopens the first loadable candidate, joining all failures. `SystemCandidates` lists a soname's usual paths, including the NixOS system profile. `GoString` copies a C string |
| `intconv` | Integer conversion without silent wraparound: `Exact` errors, `Must` panics, `Clamp` saturates, `Duration` scales a count. `Uint32Bits`, `Uint64Bits`, `Int32Bits`, `Int64Bits` reinterpret two's-complement bits |
| `atomicfile` | `Write`, `WriteFile`, `WriteSeekable` replace a file whole: synced temporary, then rename. `WriteFileDurable` also syncs the directory. `WriteFileOwned` is a durable write that gives the replacement the owner, group, mode and SELinux label `OwnershipOf` read from an open file, as root replaces `/etc/shadow` |
| `fileuri` | `Path` decodes a local file URI (`file:/p`, `file:///p`, `file://localhost/p`; a remote host is no local path), `PathOf` takes a file URI or a plain path, `FromPath` writes a path's URI as glib does, and `Encode`, `Decode` and `DecodeString` percent-encode, keeping a stray `%` |
| `hexcolor` | `Parse` reads a CSS hex color of 3, 4, 6 or 8 digits into its straight-alpha channels, `RGBA.String` writes them back; `RGB` is an opaque color |
| `diff` | `Lines` compares two texts by line, `Words` two lines by word. A `Diff` gives its `Changes`, the `Hunks` around them with some context, their lines paired side by side, a unified `Patch`, and the new text `Without` one hunk |
| `vt` | A terminal without a window: an `io.Writer` for what a program writes to its terminal, holding the screen, the alternate screen, the history and the modes that leaves. It acts on the part of xterm's sequences shells, editors and pagers use, and encodes keys, pastes and the pointer as the program asked for them. It opens no pseudo-terminal |
| `filemagic` | The bytes that PNG, JPEG and font collection files begin with |
| `posixsh` | `Path` is `/bin/sh` |
| `assetfile` | `Open` opens an asset without blocking and rejects anything but a regular file within a size limit; `Read` reads one whole and `Map` maps one read-only, as fonts are |
| `livedb` | The SQLite databases the process has open. Closing any descriptor of a file drops the process's POSIX record locks on it, SQLite's included, so a store marks its database with `Hold` while it is open, and what reads files the user names uses `Open`, which refuses a held database, its `-wal` and its `-shm` with `ErrLive` |
| `sqlitedb` | A SQLite database on disk: `Open` makes it, holds it in `livedb`, enforces foreign keys and runs the `Migration`s it has not had. `DB.Write` is one connection and `DB.Read` a few that cannot write; `InTx` runs a transaction. `Config.Survives` is `Crash`, or `PowerCut` for what exists nowhere else |
| `textsearch` | What somebody types to find a text by, as a query of SQLite's FTS5. `Parse` reads words, `"words in quotes"` that stand together and `-word` for what a text must not have, and takes the last word, or each, for the beginning of one; `Words` is every word of a text and nothing more. `Query.Match` is for `MATCH`, `MatchIn` for one column, and `Find` tells where a text has what was asked for. Its index has the FTS5 option `Option`, and `Reindex` builds an index without texts anew when its options change. A `Vocabulary` keeps the words of an index that has `KeepVocabulary`; its `Search` goes on where what was typed finds nothing with the nearest word, and where it finds too little with the words that hold it, and `All` runs a query for each |
| `xdg` | `Env` resolves base directories (`ConfigHome`, `StateDir`, …), an app's directory under each, the system directories (`DataDirs`, `ConfigDirs`), the search paths files are looked up along (`DataSearchPath`, `ConfigSearchPath`: the home directory, then the system ones, relative entries ignored), and `user-dirs.dirs` via `UserDir`. `xdg.OS` reads the process environment |
| `peergone` | Whether a failed read or write on a socket means its peer has left: `Is` holds for `EPIPE` and `ECONNRESET` |
| `peercred` | Who is at a Unix socket's other end: `Of` reads its `Credentials` (uid, gid, pid, from `SO_PEERCRED`), `PIDFDOf` opens a `PIDFD` of that process (`SO_PEERPIDFD`), which keeps naming it after its pid is reused and tells whether it has `Exited`; `OfFD` and `PIDFDOfFD` do the same for a raw connected socket descriptor. `Adopt` takes over a pidfd handed over by other means, such as a bus's `ProcessFD`. A kernel before Linux 6.5 has none: `ErrNoPIDFD` |
| `parallel` | `Background` is how many goroutines background work (image decodes) may keep running: one fewer than GOMAXPROCS and at least one, so a frame loop in the same process always finds a processor. `Each` runs a function over every index of a range on that many goroutines, each with its own worker state, on the caller alone when that is one |
| `backoff` | `Exponential` is how long to wait before trying again what failed: `Delay` doubles from `Initial` with each failure up to `Max`, and `Check` refuses waits that do not grow |
| `endpoint` | `Parse` reads the address of a server that is sent something private: `https`, or `http` only to this machine |
| `lru` | `Cache` is the byte-budget least-recently-used map every decoded or rendered cache shares (shaped text, glyph, shadow and path masks, stylesheet images): `Get` refreshes an entry, `Fetch` builds a missing one outside the lock and keeps the first of two racing builds, `Put` evicts the coldest entries past the budget and always keeps the one put; entries live in shared chunks, so churn allocates nothing |
| `procwait` | The end of a process that is no child: `Open(pid)` holds the process by its pidfd and `Wait` returns once it has ended |
| `procstat` | A process's `/proc/<pid>/stat`: `Of(pid)` and `Read(path)` return its command name, state, CPU ticks (user plus system) and start time, parsing the command name by its last `)` so a name holding one stays whole; `Parse` takes a stat file already read |
| `kernfile` | Reads the files of procfs, sysfs and cgroupfs with open, read and close alone, where the `os` package sets each up for the runtime's poller: a `Reader` keeps one buffer from file to file and takes names relative to an open directory (`Read`, `ReadAt`, `ReadUntil`, `ReadLinkAt`, `OpenDirAt`), and `Fields` walks the `key: value` lines of a status file in place |
| `debug` | `Log` traces only in builds with the `lysdebug` tag; otherwise it compiles out with its arguments. `LYS_DEBUG` selects categories: unset, empty or `*` for all, a comma-separated list for those, `-name` to exclude one |
| `logutil` | The injectable `*slog.Logger` the libraries emit through; a discarding sink, made when first asked for, until `Set` |
| `timerfd` | One kernel timer on a clock that goes on through a suspend, unlike the runtime's timers. `New(Realtime)` is armed for a `time.Time` and also wakes with `ErrClockSet` when the wall clock is set; `New(Boottime)` is armed for a `Boot`, the time since boot, which nothing sets. `Alarm` tells of the firings on a channel |
| `wallclock` | `SystemClock` is the time a clock on screen shows: `Now` in the zone set now, which it follows through changes to the zone file (`LocaltimePath`) unless `TZ` is set, and `Arm`, which runs a callback at a wall-clock time, or at once when the clock is set or the zone changes |
| `testbuild` | `Race`, `AllocBudgetsHold`, `SkipAllocBudget` and `GoroutineID`, for tests that depend on how the binary was built or which goroutine runs; `RequireNoInit` fails the test of a package that runs code when imported (an init function, or a package-level variable the compiler cannot lay out statically), read from the test binary's own init trace; `Allocated`, `AllocatedAfter` and `Mallocs` count what a function allocates (objects and bytes) on one P after waiting goroutines ran, `AllocatedAfter` running the caller's warm-up uncounted on that same P so per-P caches start warm; measurements take turns; `ReadCalls` is how many read system calls a function makes. Allocation gates go through these: a lint rule refuses reading MemStats allocation counters in tests |
