package portal

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/pipewire/pwtest"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// geometry is the outputs' logical geometry as lys-wm reports it.
func (l lysWM) geometry() ([]outputGeometry, error) {
	outputs, err := l.client.Outputs(context.Background())
	geometry := make([]outputGeometry, 0, len(outputs))
	for _, o := range outputs {
		geometry = append(geometry, outputGeometry{name: o.Name, x: int32(o.Rect.X), y: int32(o.Rect.Y), width: int32(o.Rect.Width), height: int32(o.Rect.Height)})
	}
	return geometry, err
}

func lysWMOutput(t *testing.T, wm *wmclient.Client, name string) (wmipc.Output, bool) {
	t.Helper()
	outputs, err := wm.Outputs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(outputs, func(o wmipc.Output) bool { return o.Name == name })
	if i < 0 {
		return wmipc.Output{}, false
	}
	return outputs[i], true
}

// On a real lys-wm, a virtual source adds an output lys-wm lists, the
// stream is that output's size, and closing the session removes it.
func TestScreenCastVirtualOnLysWM(t *testing.T) {
	var wm *wmclient.Client
	r := newRig(t, func(b *Backend) {
		wm = lyswmtest.Headless(t)
		b.screenCast = newScreenCast(sessionRequestsOf(b), b.castReminder(), screenStreams{openDevice: openVulkanAllocator, now: time.Now}.start, lysWM{wm}.geometry, lysWM{wm})
	})
	pwtest.Start(t)
	serveDialogs(t, r, true)
	if got := announcedSources(t, r); got != pickedSources|sourceVirtual {
		t.Fatalf("on lys-wm AvailableSourceTypes %#x was announced", got)
	}
	if got := readSources(t, r); got != pickedSources|sourceVirtual {
		t.Fatalf("on lys-wm AvailableSourceTypes = %#x", got)
	}
	r.castSession(t, Vardict{"types": dbus.MakeVariant(sourceVirtual)})
	code, res := r.castStart(t)
	if code != portalrequest.ResponseSuccess {
		t.Fatalf("Start = %d", code)
	}
	out, ok := lysWMOutput(t, wm, "VIRT-1")
	if !ok || out.Mode != (wmipc.Mode{Width: 1920, Height: 1080, RefreshMHz: virtualRefreshMHz}) || out.Scale != virtualScale {
		t.Fatalf("lys-wm lists the virtual output as %+v (%v)", out, ok)
	}
	streams := castStreams(t, res)
	if len(streams) != 1 || streams[0].Props["source_type"].Value() != sourceVirtual || pair(streams[0].Props["size"]) != [2]int32{1920, 1080} {
		t.Fatalf("streams = %+v", streams)
	}
	s, live := r.backend.sessions.get(sessA)
	if !live {
		t.Fatal("the session is gone")
	}
	st, ok := r.backend.screenCast.stream(s, streams[0].Node)
	if !ok {
		t.Fatal("the session does not run its stream")
	}
	if w, h := st.stream.Size(); w != int32(out.Mode.Width) || h != int32(out.Mode.Height) {
		t.Fatalf("the stream is %dx%d, its output %dx%d", w, h, out.Mode.Width, out.Mode.Height)
	}
	if err := r.client.Object(BusName, sessA).Call(SessionIface+".Close", 0).Err; err != nil {
		t.Fatal(err)
	}
	if _, ok := lysWMOutput(t, wm, "VIRT-1"); ok {
		t.Fatal("the virtual output outlived its session")
	}
}
