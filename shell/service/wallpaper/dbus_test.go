package wallpaper

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func dial(t *testing.T, addr string) *dbus.Conn {
	t.Helper()
	conn, err := dbus.Connect(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestDaemonRoundTrip(t *testing.T) {
	addr := dbustest.Start(t).Address
	svc := New(Options{Extractor: extract.Config{Tool: extract.None}, Rand: seeded()})
	svc.RegisterMonitor("DP-1")
	svc.RegisterMonitor("DP-2")
	release, err := Export(dial(t, addr), svc)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	client := NewClient(dial(t, addr))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dir := imageDir(t, "a.png", "b.png")
	if err := client.SetWallpaper(ctx, filepath.Join(dir, "a.png"), "DP-2"); err != nil {
		t.Fatal(err)
	}
	if got, _ := client.WallpaperForMonitor(ctx, "DP-2"); got != filepath.Join(dir, "a.png") {
		t.Errorf("WallpaperForMonitor = %q", got)
	}
	if got, _ := client.WallpaperForMonitor(ctx, ""); got != "" {
		t.Errorf(`WallpaperForMonitor("") = %q, want ""`, got)
	}
	if err := client.SetFitMode(ctx, "CENTER", "DP-1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := client.GetFitMode(ctx, "DP-1"); got != "center" {
		t.Errorf("GetFitMode = %q", got)
	}
	if got, _ := client.GetFitMode(ctx, "nope"); got != "fill" {
		t.Errorf("unknown monitor fit = %q, want the default fill", got)
	}
	// A bad mode is InvalidArgs carrying the parse message.
	var dbusErr dbus.Error
	if err := client.SetFitMode(ctx, "tile", ""); !errors.As(err, &dbusErr) ||
		dbusErr.Name != dbusx.NameInvalidArgs || dbusErr.Body[0] != "Invalid fit mode: tile" {
		t.Errorf("tile = %#v", err)
	}
	if err := client.SetWallpaper(ctx, "/nonexistent.png", ""); !errors.As(err, &dbusErr) ||
		dbusErr.Name != dbusx.NameNotFound || dbusErr.Body[0] != "image not found: /nonexistent.png" {
		t.Errorf("missing image = %#v", err)
	}

	for _, dir := range []string{"/nonexistent", imageDir(t)} {
		if err := client.StartCycling(ctx, dir, 300, "sequential"); !errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("StartCycling(%s) = %v, want ErrNotFound", dir, err)
		}
	}
	if on, _ := client.GetIsCycling(ctx); on {
		t.Error("cycling before start")
	}
	if err := client.StartCycling(ctx, dir, 300, "sequential"); err != nil {
		t.Fatal(err)
	}
	if on, _ := client.GetIsCycling(ctx); !on {
		t.Error("not cycling after start")
	}
	if err := client.StartCycling(ctx, dir, 300, "random"); !errors.As(err, &dbusErr) || dbusErr.Name != dbusx.NameInvalidArgs {
		t.Errorf("bad cycling mode = %#v", err)
	}
	if err := client.Next(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := client.WallpaperForMonitor(ctx, "DP-1"); got != filepath.Join(dir, "b.png") {
		t.Errorf("after Next = %q", got)
	}
	if err := client.Previous(ctx); err != nil {
		t.Fatal(err)
	}
	if err := client.StopCycling(ctx); err != nil {
		t.Fatal(err)
	}

	if err := client.SetThemingMonitor(ctx, "DP-2"); err != nil {
		t.Fatal(err)
	}
	obj := client.conn.Object(ServiceName, ServicePath)
	v, err := obj.GetProperty(Interface + ".ThemingMonitor")
	if err != nil || v.Value() != "DP-2" {
		t.Errorf("ThemingMonitor property = %v %v", v, err)
	}
	if v, err := obj.GetProperty(Interface + ".IsCycling"); err != nil || v.Value() != false {
		t.Errorf("IsCycling property = %v %v", v, err)
	}
	if err := obj.SetProperty(Interface+".IsCycling", dbus.MakeVariant(true)); err == nil {
		t.Error("a read-only property accepted a write")
	}

	if err := client.remote.Call(ctx, "RegisterMonitor", nil, "HDMI-1"); err != nil {
		t.Fatal(err)
	}
	names, _ := client.ListMonitors(ctx)
	if strings.Join(names, ",") != "DP-1,DP-2,HDMI-1" {
		t.Errorf("ListMonitors = %v", names)
	}
	if err := client.remote.Call(ctx, "UnregisterMonitor", nil, "HDMI-1"); err != nil {
		t.Fatal(err)
	}
	if names, _ := client.ListMonitors(ctx); len(names) != 2 {
		t.Errorf("after unregister = %v", names)
	}
}

func TestDaemonEmitsColorsExtracted(t *testing.T) {
	addr := dbustest.Start(t).Address
	svc := New(Options{Extractor: extract.Config{Tool: extract.None}, Rand: seeded()})
	release, err := Export(dial(t, addr), svc)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	listener := dial(t, addr)
	signals, _ := dbusxtest.Signals(t, listener, 4, dbus.WithMatchInterface(Interface), dbus.WithMatchMember("ColorsExtracted"))
	if err := NewClient(dial(t, addr)).ExtractColors(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sig := waittest.For(t, signals, "ColorsExtracted after ExtractColors"); sig.Path != ServicePath {
		t.Errorf("signal path = %v", sig.Path)
	}
}

func TestExportRefusesAnOwnedName(t *testing.T) {
	dbusxtest.RequireTakenNameRefused(t, dbustest.Start(t), ServiceName, ServicePath, Interface, func(conn *dbus.Conn) error {
		_, err := Export(conn, New(Options{}))
		return err
	})
}

func TestTheDaemonIntrospectsItsMethodsPropertiesAndSignal(t *testing.T) {
	bus := dbustest.Start(t)
	release, err := Export(bus.Conn(t), New(Options{}))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var xml string
	if err := bus.Conn(t).Object(ServiceName, ServicePath).Call(dbusx.IntrospectableInterface+".Introspect", 0).Store(&xml); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name="` + Interface + `"`, `name="SetWallpaper"`, `name="IsCycling" type="b" access="read"`, `name="ThemingMonitor" type="s" access="read"`, `name="ColorsExtracted"`} {
		if !strings.Contains(xml, want) {
			t.Errorf("the introspection lacks %s:\n%s", want, xml)
		}
	}
	var all map[string]dbus.Variant
	if err := bus.Conn(t).Object(ServiceName, ServicePath).Call(dbusx.PropertiesInterface+".GetAll", 0, Interface).Store(&all); err != nil || len(all) != 2 || all["IsCycling"].Value() != false {
		t.Fatalf("GetAll = %v, %v", all, err)
	}
}
