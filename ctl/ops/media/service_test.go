package media

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
)

// player is an MPRIS player on the bus that does what it is told.
type player struct {
	props *prop.Properties
	calls dbustest.Var[[]string]
}

func (p *player) did(call, status string) *dbus.Error {
	p.calls.Store(append(p.calls.Load(), call))
	if status != "" {
		p.props.SetMust(mpris.PlayerIface, "PlaybackStatus", status)
	}
	return nil
}

func (p *player) Play() *dbus.Error      { return p.did("Play", "Playing") }
func (p *player) Pause() *dbus.Error     { return p.did("Pause", "Paused") }
func (p *player) PlayPause() *dbus.Error { return p.did("PlayPause", "Paused") }
func (p *player) Stop() *dbus.Error      { return p.did("Stop", "Stopped") }
func (p *player) Next() *dbus.Error      { return p.did("Next", "") }
func (p *player) Previous() *dbus.Error  { return p.did("Previous", "") }

func (p *player) SetPosition(_ dbus.ObjectPath, micros int64) *dbus.Error {
	p.props.SetMust(mpris.PlayerIface, "Position", micros)
	return nil
}

func startPlayer(t *testing.T, id, identity, status string) *player {
	t.Helper()
	conn := dbustest.SessionConn(t)
	p := &player{}
	var err error
	if p.props, err = prop.Export(conn, mpris.ObjectPath, prop.Map{
		mpris.RootIface: {"Identity": {Value: identity, Emit: prop.EmitTrue}},
		mpris.PlayerIface: {
			"PlaybackStatus": {Value: status, Emit: prop.EmitTrue},
			"LoopStatus":     {Value: "None", Writable: true, Emit: prop.EmitTrue},
			"Shuffle":        {Value: false, Writable: true, Emit: prop.EmitTrue},
			"Position":       {Value: int64(5_000_000), Emit: prop.EmitFalse},
			"Volume":         {Value: 0.5, Emit: prop.EmitTrue},
			"CanSeek":        {Value: true, Emit: prop.EmitTrue},
			"CanGoNext":      {Value: true, Emit: prop.EmitTrue},
			"CanGoPrevious":  {Value: false, Emit: prop.EmitTrue},
			"Metadata": {Emit: prop.EmitTrue, Value: map[string]dbus.Variant{
				"xesam:title":  dbus.MakeVariant("Song"),
				"mpris:length": dbus.MakeVariant(int64(60_000_000)),
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Export(p, mpris.ObjectPath, mpris.PlayerIface); err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, conn, id)
	return p
}

// serve is the shell with the media service, by its connection.
func serve(t *testing.T) *dbus.Conn {
	t.Helper()
	conn := dbustest.SessionConn(t)
	svc, err := mpris.New(conn, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	shellbustest.Serve(t, conn, mpris.NewDaemon(svc).Export)
	return conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

// TestTheServiceOverMedia1 holds the adapter to the media service itself.
func TestTheServiceOverMedia1(t *testing.T) {
	dbustest.Session(t)
	spotify := startPlayer(t, spotifyID, "Spotify", "Playing")
	vlc := startPlayer(t, vlcID, "VLC", "Paused")
	serve(t)
	connections := connect(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"status", done("Player\tSpotify\nState\tplaying\nTitle\tSong\nArtist\t\nID\t" + spotifyID + "\nAlbum\t\nLength\t1m0s\nLoop\tnone\nShuffle\toff\nVolume\t50%\n")},
		{"pause", done("")},
		{"play", done("")},
		{"toggle", done("")},
		{"next -p spotify", done("")},
		{"previous", failed(1, "previous", "the media service: "+spotifyID+" cannot go to a previous track")},
		{"stop", done("")},
		{"position", done("5s\t1m0s\n")},
		{"position +10", done("15s\t1m0s\n")},
		{"position 40", done("40s\t1m0s\n")},
		{"position", done("40s\t1m0s\n")},
		{"position +40", done("1m0s\t1m0s\n")},
		{"position 61", failed(2, "position", "1m1s is past the end of the track, which is 1m0s long\nRun 'lysctl media position --help' for how to use it.")},
		{"shuffle toggle", done("on\n")},
		{"shuffle", done("on\n")},
		{"shuffle off", done("off\n")},
		{"shuffle", done("off\n")},
		{"loop track", done("track\n")},
		{"loop", done("track\n")},
		{"use vlc", done("VLC\n")},
		{"play", done("")},
	} {
		if got := clitest.Run(Noun(connections), append([]string{"media"}, strings.Fields(tc.args)...)...); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if got, want := spotify.calls.Load(), []string{"Pause", "Play", "PlayPause", "Next", "Stop"}; !slices.Equal(got, want) {
		t.Errorf("Spotify was asked %q, want %q", got, want)
	}
	if got, want := vlc.calls.Load(), []string{"Play"}; !slices.Equal(got, want) {
		t.Errorf("VLC was asked %q, want %q", got, want)
	}
}

func TestAWatchFollowsThePlayersUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	spotify := startPlayer(t, spotifyID, "Spotify", "Playing")
	shell := serve(t)
	m, err := onMedia1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var states []mpris.PlaybackState
	for now, err := range follow(t.Context(), m, chosen{}) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("the watch ended with %v, want ErrNotRunning", err)
			}
			break
		}
		states = append(states, now.Player.State)
		if len(states) == 1 {
			spotify.props.SetMust(mpris.PlayerIface, "PlaybackStatus", "Paused")
			continue
		}
		_ = shell.Close()
	}
	if want := []mpris.PlaybackState{mpris.StatePlaying, mpris.StatePaused}; !slices.Equal(states, want) {
		t.Errorf("watched %v, want %v", states, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range [][]string{{"list"}, {"status"}, {"toggle"}, {"next", "-p", "vlc"}, {"position"}, {"shuffle", "on"}, {"loop"}, {"use", "vlc"}, {"watch"}} {
		got := clitest.Run(Noun(connections), append([]string{"media"}, args...)...)
		if got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the media service is not running") {
			t.Errorf("%q: %+v, want status 3", args, got)
		}
	}
}
