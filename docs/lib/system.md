# System services

## pipewire

`pipewire` is a ScreenCast video producer that speaks PipeWire's native protocol,
without libpipewire. A cycle runs when the source has a frame.

```go
package main

import (
	"log"
	"time"

	"github.com/stubbedev/lys/lib/pipewire"
	"github.com/stubbedev/lys/lib/xdg"
)

type gray struct{}

func (gray) Fill(dst []byte) ([]pipewire.Rect, bool) {
	for i := range dst {
		dst[i] = 0x80
	}
	return nil, true
}

func main() {
	p, err := pipewire.Start(xdg.OS, time.Now, pipewire.Config{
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
| `FPS` | Maximum frame rate, advertised and paced. Required |
| `Transform` | Constant `spa_meta_videotransform` value (the output's transform; 0 for a window) |
| `Source` | Fills frames |
| `Dmabufs` | Optional; a `DmabufSource` that fills GPU buffers, bound with `Dmabufs` |
| `Cursor` | Optional; carries the pointer as metadata instead of in the frame |

`Source.Fill` copies one frame and returns the damage (nil is the whole frame);
false skips the cycle. A source may also implement:

| Interface | Effect |
| --- | --- |
| `FrameNotifier` | Signals when a GPU frame is ready instead of being polled |
| `Resizable` | Frames change size, and the producer renegotiates |
| `Restarter` | Told when the consumer's buffers are replaced |

## eis

`eis` is an EIS server, the receiving end of libei, as a portal's `ConnectToEIS`
needs it.

| Call | Does |
| --- | --- |
| `Pair` | Makes a socket pair, serves a `Handler` on one end and returns a `Sender` and the client's end |
| `Serve` | Serves a `Handler` on an existing connection |
| `NewReceiver` | Serves a receiver context: the caller emulates input on the client's keyboard and pointer |

```go
sender, client, err := eis.Pair(handler, "seat0", []eis.Region{{Width: 1920, Height: 1080, Scale: 1}})
if err != nil {
	return err
}

defer sender.Close()
```

Hand `client` to the app. `Pair` and `Serve` advertise a seat with a pointer and a keyboard, plus an absolute
pointer and a touchscreen over the given `Region`s.

## dbusx

`dbusx` serves and calls D-Bus interfaces on the [patched
godbus](/lib/third-party/godbus). Import that copy, not upstream: `dbusx` takes its
`Conn`.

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

A D-Bus method is an exported method whose last result is `*dbus.Error`.
Introspection is generated.

Serving:

| Need | Use |
| --- | --- |
| One interface under a well-known name | `Serve` with a `Service` |
| Several interfaces at one path, all or nothing | `Export` with `Interface`s |
| Several services under one name | `Service.Export` for each, then `Own` once; `ErrNameTaken` if owned |
| Computed and writable properties | `Getters`, `Setters` |
| A property that is announced when it changes | `NewPublished`, listed in `Published`; then `Set` |
| Methods run one at a time in arrival order | `Interface.Ordered` |
| An error the client can tell apart | `Refuse`, `InvalidArgs`, `Failed` |

Calling:

| Need | Use |
| --- | --- |
| The system or session bus, with a timeout | `DialSystem`, `DialSession` |
| A service's methods | `NewRemote` with an `Address`, then `Remote.Call`; `Ask` for one returned value |
| A method for which polkit may ask the user | `Remote.CallInteractively` |
| A property read once, or followed | `Read`, `Follow`; `ReadAll`, `FollowAll` for several |
| A service that starts or restarts | `WatchOwner`, `NameOwner` |
| One peer's signals, decoded | `WatchSignals` with an `On` route per signal |

### Properties

Declare a property once, for its server and its clients:

```go
var state = dbusx.Property[State, wireState]{Name: "State", Encode: toWire, Decode: fromWire}
```

```go
published := dbusx.NewPublished(state, initial)
published.Set(next)

now, err := dbusx.Read(ctx, remote, state)
if err != nil {
	return err
}

watch, err := dbusx.Follow(ctx, remote, state, show, report)
```

The server lists `published` in `Service.Published`. `Follow` hands over the value now and each one announced, across restarts of the
service. It reports `ErrNotRunning` while there is no service.

### Errors

```go
func (s *service) Open(id string) *dbus.Error {
	return dbusx.Refuse(fmt.Errorf("open %q: %w", id, dbusx.ErrNotFound))
}
```

```go
if err := remote.Call(ctx, "Open", nil, id); errors.Is(err, dbusx.ErrNotFound) {
	return create(id)
}
```

`Refuse(err)` answers under the D-Bus name of the error that `err` wraps. What
`Remote.Call`, `Read` and `Follow` return satisfies `errors.Is` with the same value:

| D-Bus name | Go value |
| --- | --- |
| `dev.stubbe.lys.Error.NotFound` | `ErrNotFound` |
| `dev.stubbe.lys.Error.Refused` | `ErrRefused` |
| `dev.stubbe.lys.Error.Cancelled` | `ErrCancelled` |
| `dev.stubbe.lys.Error.Unavailable`, and an object or interface the service does not serve | `ErrUnavailable` |
| `dev.stubbe.lys.Error.Busy` | `ErrBusy` |
| `org.freedesktop.DBus.Error.InvalidArgs` | `ErrInvalidArgs` |
| No owner on the name, or one that left without answering | `ErrNotRunning` |

A call starts a stopped service only when its `Address` is `Activatable`; reading
and following a property never do.

### Signals

```go
type opened struct{ ID string }

var openedSignal = dbusx.NewSignal[opened]("org.example.Greeter", "Opened")
```

```go
if err := openedSignal.Emit(conn, "/org/example/Greeter", opened{ID: "a"}); err != nil {
	return err
}
watch, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner("org.example.Greeter"), report,
	dbusx.On(openedSignal, "/org/example/Greeter", func(o opened, _ dbus.Sequence) error {
		log.Print("opened ", o.ID)
		return nil
	}))
```

`WatchSignals` listens to `FromOwner(name)` or `FromBus()` and takes these routes:

| Route | Takes |
| --- | --- |
| `On` | One signal of one object |
| `OnUnder` | One signal of every object in a path namespace |
| `OnOthers` | Every other signal of an interface; list it last |
| `OnOwnerChange` | One name changing owner |
| `OnNameOwnerChanged`, `OnNameLost` | Any name changing owner, or losing it |

- `Route.WithArg0` and `Route.WithArg0Namespace` narrow a route by its first
  argument.
- `PropertiesChanged`, `InterfacesAdded` and `InterfacesRemoved` are declared
  signals.
- Handlers run in arrival order on one goroutine and own the descriptors they are
  given. `PropertiesChanged` and `InterfacesAdded` handlers only borrow theirs.
- A signal channel of your own comes off the connection with `RemoveSignal`.

## pulse/native

`pulse/native` is a client for PulseAudio's native protocol, which PulseAudio and
`pipewire-pulse` serve. It covers introspection, volume and mute, subscriptions,
record and playback streams, and the sample cache.

```go
conn, err := native.Dial(ctx, xdg.OS, native.Options{ClientName: "example"})
if err != nil {
	return err
}

defer conn.Close()
sinks, err := conn.Sinks(ctx)
if err != nil {
	return err
}

for _, sink := range sinks {
	if err := conn.SetSinkMute(ctx, sink.Index, true); err != nil {
		return err
	}
}
```

- A playback `Write` blocks until the server asks for audio; `Cork` pauses it.
- `Close` waits for running `OnSubscribe` handlers. Requests then fail with
  `ErrClosed`.

## logind

`logind` is a client for `org.freedesktop.login1`. Each call ends with the caller's
context or after `CallTimeout`.

```go
conn, err := logind.Dial(ctx)
if err != nil {
	return err
}

defer conn.Close()
manager := logind.NewManager(conn)
hold, err := manager.Inhibit(ctx, logind.InhibitSleep, "example", "Saving", logind.InhibitDelay)
if err != nil {
	return err
}

defer hold.Close()
```

| Need | Use |
| --- | --- |
| The system bus | `Dial` |
| The caller's session | `NewManager(conn).GetSession(ctx, logind.AutoSession)` |
| The session of a process | `Manager.GetSessionByPID` |
| Suspend, reboot, power off | `Manager.Power` with a `PowerAction` |
| Delay or block sleep, idle, shutdown, lid | `Manager.Inhibit` with an `InhibitWhat` set and an `InhibitMode` |
| Lock state | `Session.Lock`, `LockedHint`, `SetLockedHint`, `WaitLocked` |
| Whether someone is at the session | `Session.Status`, `Session.FollowStatus` |
| Sessions that begin or end | `Manager.WatchSessions` |
| Device access for a compositor | `Session.TakeControl`, `TakeDevice`, `PauseDeviceComplete`, `ReleaseDevice` |
| Backlight | `Session.SetBrightness` |
| Sleep, lock, device and property signals | `Session.Watch` |

## polkit

`polkit` is a client for polkitd's Authority (`org.freedesktop.PolicyKit1`).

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
| The subject for a socket peer | `ProcessOfPIDFD` with its `peercred.PIDFD`; `ProcessOf` with its `peercred.Credentials` on a kernel before 6.5 |
| The subject for a logind session | `UnixSession` |
| Whether a subject may do something | `Authority.CheckAuthorization`, then `AuthorizationResult.Verdict` |
| An authentication agent's registration | `Authority.RegisterAuthenticationAgent`, `UnregisterAuthenticationAgent` |
| The registered actions | `Authority.EnumerateActions` |
| Retained authorizations | `Authority.EnumerateTemporaryAuthorizations`, `RevokeTemporaryAuthorizations`, `RevokeTemporaryAuthorizationByID` |
| polkitd's `Changed` signal | `Changed`, `ChangedMatch` |

- A verdict is `Authorized`, `Denied`, `Dismissed` or `Challenge`.
- A check may wait for a person, so only its context bounds it. Ending the context
  takes the dialog down.
- Prefer a pidfd: polkit 124 and later then decide about that very process, not a
  later one with the same pid.

## busauth

`busauth` names who calls a system-bus service and asks polkit whether they may.

```go
func (s *service) Apply(sender dbus.Sender) *dbus.Error {
	allowed := busauth.Polkit(s.conn, "org.example.apply")
	return busauth.Answer(s.conn, sender, time.Minute, func(ctx context.Context, c busauth.Caller) error {
		if err := allowed(ctx, c); err != nil {
			return err
		}
		return s.apply(ctx)
	})
}
```

| Name | Role |
| --- | --- |
| `Run` | Runs a call for its `Caller`, whose credentials the bus gives |
| `Polkit` | The `Authorizer` that checks an action, letting the caller authenticate; a refusal is `dbusx.ErrRefused` |
| `Answer` | Runs a method within a timeout and answers through `dbusx.Refuse` |

## shellbus

`shellbus` names the session bus name lys-shell owns (`shellbus.Name`,
`dev.stubbe.lys.Shell1`) and the object path of each interface it serves. The package
of each interface exports its `dbusx.Address`.

`dbusx.ErrNotRunning` means no shell runs; `dbusx.ErrUnavailable` means a shell
without that interface.

## portaldialogs

`portaldialogs` is the `dev.stubbe.lys.PortalDialogs1` contract: the dialogs
lys-shell shows for the desktop-portal backend, the password prompt and administrator
authentication.

| Type | Role |
| --- | --- |
| `Host` | Implemented by a shell; each call blocks until the user answers |
| `Daemon` | Serves a `Host`: `NewDaemon`, then `Export` |
| `Client` | Calls the service, bounded only by its `ctx`; `WatchAuthentication` follows an authentication |
| `Emitter` | Sends the authentication signals |
| `Caller`, `Choice` | The request context every dialog receives |

## fdnotify

`fdnotify` is the client side of `org.freedesktop.Notifications`.

```go
posted, err := fdnotify.Notify(ctx, conn, fdnotify.Message{
	AppName: "Example",
	Summary: "Copied",
	Timeout: 5 * time.Second,
})
```

| Name | Role |
| --- | --- |
| `Notify` | Posts a `Message`; `Posted.ID` is its id |
| `Close`, `Capabilities` | `CloseNotification` and `GetCapabilities` |
| `Message.Args` | The `Notify` argument tuple, for a caller with a bus of its own |
| `ExpireTimeout` | A timeout as `expire_timeout`: zero is the daemon's default, negative never expires |
| `ActionInvoked`, `ActivationToken`, `NotificationClosed` | The daemon's signals |
| `ActionLooksHint` | Gives buttons an icon and a menu in lys-shell; other daemons show plain buttons |

## desktopnotify

`desktopnotify` posts notifications and waits for their buttons.

```go
answer, err := desktopnotify.AskOnce(desktopnotify.Question{
	Notice:  desktopnotify.Notice{AppName: "Example", Summary: "Update ready"},
	Actions: []desktopnotify.Action{{Key: "restart", Label: "Restart"}},
})
if err != nil {
	return err
}

if answer.Pressed && answer.Key == "restart" {
	return restart()
}
```

| Function | Role |
| --- | --- |
| `Sender.Send` | Posts a `Notice` |
| `Sender.Ask` | Posts a `Question` and waits for its `Answer`: the button pressed and its activation token |
| `Sender.AskWhile` | `Ask` that withdraws the notification when its context ends |
| `Sender.Offer` | Posts a question whose press the daemon answers itself |
| `AskOnce`, `Notify` | `Ask` and `Send` on a session bus connection of their own |

A daemon that leaves ends the wait with `dbusx.ErrNotRunning`.

## wmipc

`wmipc` holds the types of [lys-wm's IPC socket](/wm/ipc): requests, results, events
and error codes. `wmipc/wmclient` is the client, with a method per request.

```go
socket, err := wmclient.Find(os.Getenv)
if err != nil {
	return err
}

client := wmclient.New(socket)
windows, err := client.Windows(ctx)
if err != nil {
	return err
}

for _, window := range windows {
	fmt.Println(window.ID, window.Title)
}
return client.Dispatch(ctx, "togglefloating")
```

| Call | Does |
| --- | --- |
| `Find` | The session's socket |
| `Watch` | Streams the event kinds it is given |
| `WatchSnapshot` | The same, starting with the current state |
| `Capture` | Opens an input capture |

An `*Error` matches `ErrNotFound`, `ErrRefused` and the others with `errors.Is`. A
lys-wm of another protocol version is a `*VersionError`.

## i3ipc

`i3ipc` is the wire format of the IPC socket of i3 and sway: `Write` sends a message,
`Read` returns the next, and `Type.IsEvent` tells an event from a reply.

```go
if err := i3ipc.Write(conn, i3ipc.GetWorkspaces, nil); err != nil {
	return err
}
_, payload, err := i3ipc.Read(conn)
```

## pam

`pam` binds libpam through purego. `CheckLibrary` reports whether libpam loads.

```go
txn, err := pam.Start("login", user, "", func(messages []pam.Message) ([]pam.Reply, int32) {
	replies := make([]pam.Reply, len(messages))
	for i, m := range messages {
		if m.Style == pam.PromptEchoOff {
			replies[i] = pam.Reply{Text: password, Set: true}
		}
	}
	return replies, pam.Success
})
if err != nil {
	return err
}

status := txn.Authenticate()
defer func() { txn.End(status) }()
if status != pam.Success {
	return errors.New(txn.Strerror(status))
}
```

- The third argument of `Start`, if set, is read instead of `/etc/pam.d`.
- A `Converse` function answers each batch of `Message`s with `Reply`s or a PAM error
  code.
- `Txn` wraps `Authenticate`, `AcctMgmt`, `Chauthtok`, `Setcred`, `OpenSession`,
  `CloseSession`, `Putenv`, `Getenvlist`, `Authtok`, `Strerror` and `End`.

## userdb

`userdb` resolves users and groups through systemd-userdbd's Varlink socket
(`SocketPath`), so NSS sources, drop-in records and systemd-homed all answer.

```go
conn, err := userdb.Dial(ctx, userdb.SocketPath)
if err != nil {
	return err
}

defer conn.Close()
user, err := conn.UserByName(ctx, "ada")
if errors.Is(err, userdb.NoRecordFound) {
	return fmt.Errorf("no user ada")
}
if err != nil {
	return err
}

fmt.Println(user.UID, user.Home)
```

| Call | Returns |
| --- | --- |
| `Dial(ctx, path)` | A `Conn` |
| `UserByName`, `UserByUID`, `GroupByName` | One record |
| `Memberships` | The groups besides the primary one |
| `LookupUID` | One lookup on a connection of its own |

An unknown user is `NoRecordFound`. A missing socket is an error, never a fallback to
`/etc/passwd`. Calls end after `CallTimeout` (10 seconds).

## shacrypt

`shacrypt` makes and checks SHA-512 crypt(3) hashes, the `$6$` form in `/etc/shadow`.

```go
hash := shacrypt.Hash(password)
same, err := shacrypt.Verify(password, hash)
```

| Call | Does |
| --- | --- |
| `Hash(password)` | Hashes with a random 16-character salt and 5000 rounds |
| `Verify` | Checks a password against a stored hash in constant time |
| `ParseSetting`, `Setting.Hash` | Hash with a given salt and `rounds=` (1000 to 999,999,999) |
| `CheckHash` | Accepts only a whole hash, before it is written to `/etc/shadow` |

## appearance, portalsettings

`appearance` holds the color scheme, accent and contrast as values.
`portalsettings.Monitor` follows them, the icon theme and the fonts over the
xdg-desktop-portal Settings interface. Without a session bus every value reads
unknown.

```go
monitor := portalsettings.New()
defer monitor.Close()
off := monitor.OnColorSchemeChange(func(scheme appearance.ColorScheme) { repaint(scheme) })
defer off()
repaint(monitor.ColorScheme())
```

## icons, icontheme

`icons` looks up freedesktop icon themes, with hicolor and the bundled
[Lucide](https://lucide.dev) icons as fallbacks, and caches rasters per name, size
and scale. The scale is in 120ths, so 180 is 1.5.

```go
cache := icons.New(xdg.OS, "Adwaita")
icon, err := cache.Icon("folder", 24, 180)
```

`icontheme` is a narrower form for programs that only rasterize named
icons.

## i18n

`i18n` reads GNU `.mo` and `.po` catalogs with plural forms and message contexts, and
resolves locales from the environment.

```go
catalog, err := i18n.LoadSystem(xdg.OS, "example", i18n.Languages(os.Getenv))
if err != nil {
	return err
}

fmt.Println(catalog.Get("Open"))
fmt.Println(catalog.GetN("one file", "many files", 3))
```

## glibclocale

`glibclocale` reads glibc's compiled locale data without libc. `System(env)` searches
`LOCPATH`, `LOCALE_ARCHIVE` and `/usr/lib/locale`.

```go
locale, err := glibclocale.System(xdg.OS).Time("da_DK.UTF-8")
if err != nil {
	return err
}

today, err := locale.Format("%A %e %B", time.Now())
```

| Call | Does |
| --- | --- |
| `List` | The installed locales, as `locale -a` |
| `Numeric`, `Monetary`, `Time` | A locale's categories |
| `Time.Format` | Formats a time with strftime conversions |

A missing locale is an error, never C. musl has only C and POSIX.

## Small helpers

Files and paths:

| Package | Purpose |
| --- | --- |
| `atomicfile` | Replaces a file whole: `Write`, `WriteFile`, `WriteSeekable`; `WriteFileDurable` also syncs the directory; `WriteFileOwned` also sets owner, mode and SELinux label |
| `assetfile` | Opens, reads or maps an asset: a regular file within a size limit |
| `fileuri` | Local file URIs: `Path`, `PathOf`, `FromPath`, and percent-encoding |
| `filemagic` | The bytes that files of a format begin with |
| `kernfile` | Reads procfs, sysfs and cgroupfs files with one reused buffer |
| `xdg` | XDG base and user directories, and the search paths of data and config files |
| `posixsh` | The path of `/bin/sh` |

```go
err := atomicfile.WriteFile("settings.json", data, 0o600)
```

Data:

| Package | Purpose |
| --- | --- |
| `sqlitedb` | Opens a SQLite database, runs its `Migration`s and gives one writer and several readers |
| `livedb` | Refuses to open a database the process holds, since closing a descriptor drops SQLite's locks |
| `textsearch` | Turns what a user types into an SQLite FTS5 query |
| `lru` | A byte-budget least-recently-used cache |
| `diff` | Compares texts by line and lines by word; hunks and unified patches |
| `hexcolor` | Reads and writes CSS hex colors |
| `intconv` | Integer conversion that errors (`Exact`), panics (`Must`) or saturates (`Clamp`) |
| `vt` | A terminal without a window: screen, history and modes, and encoded keys |

```go
db, err := sqlitedb.Open(ctx, sqlitedb.Config{
	Path:       "notes.db",
	Migrations: []sqlitedb.Migration{{Schema: "CREATE TABLE note (id INTEGER PRIMARY KEY, body TEXT NOT NULL)"}},
})
if err != nil {
	return err
}

defer db.Close()
err = db.InTx(ctx, "add a note", func(tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO note (body) VALUES (?)", "Buy milk")
	return err
})
```

Processes, sockets and time:

| Package | Purpose |
| --- | --- |
| `peercred` | The credentials or pidfd of a Unix socket's peer; `ErrNoPIDFD` before Linux 6.5 |
| `peergone` | Whether a failed read or write means the peer has left |
| `procstat`, `procwait` | A process's state and CPU time; the end of a process that is no child |
| `parallel` | Bounds background goroutines so a frame loop keeps a processor |
| `backoff` | Exponential waits between retries |
| `endpoint` | A server address that must be `https`, or `http` to this machine |
| `timerfd` | Kernel timers that go on through a suspend |
| `wallclock` | The time a clock on screen shows, following zone and clock changes |
| `clib` | Opens the first loadable library of several candidates |

```go
retry := backoff.Exponential{Initial: time.Second, Max: time.Minute}
time.Sleep(retry.Delay(attempt))

alarm, err := timerfd.NewAlarm(timerfd.Realtime)
if err != nil {
	return err
}

defer alarm.Close()
if err := alarm.Arm(time.Now().Add(time.Hour)); err != nil {
	return err
}
<-alarm.C()
```

Diagnostics and tests:

| Package | Purpose |
| --- | --- |
| `debug` | Traces in builds with the `lysdebug` tag. `LYS_DEBUG` picks categories: all, a comma-separated list, or `-name` to exclude |
| `logutil` | The `*slog.Logger` the libraries write to; silent until `Set` |
| `testbuild` | Allocation, read-call and import-cost checks for tests |
