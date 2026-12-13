package compositor

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
)

type offeringRenderer struct {
	captureRenderer
	cpu  bool
	node error
}

func (r offeringRenderer) RenderNode() (string, bool, error) {
	if r.node != nil || r.cpu {
		return "", false, r.node
	}
	return "/dev/dri/renderD128", true, nil
}

func (offeringRenderer) MainDevice() (uint64, bool) { return 0xe200, true }

func (offeringRenderer) RenderableModifiers(fourcc.Format) ([]fourcc.Modifier, error) {
	return []fourcc.Modifier{fourcc.Linear}, nil
}

func TestCapturesOfferDMABUFsOnlyFromARendererWithARenderNode(t *testing.T) {
	gpuOffer, err := offerFrom(offeringRenderer{})
	if err != nil {
		t.Fatal(err)
	}
	if gpuOffer.device == nil || len(gpuOffer.formats) == 0 {
		t.Fatalf("a renderer on a GPU with a render node offers %+v, want its device and formats", gpuOffer)
	}
	cpuOffer, err := offerFrom(offeringRenderer{cpu: true})
	if err != nil {
		t.Fatal(err)
	}
	if cpuOffer.device != nil || cpuOffer.offers(dmabufCaptureFormats[0]) {
		t.Fatalf("a renderer on the CPU offers %+v, a card node clients cannot allocate on", cpuOffer)
	}
	if _, err := offerFrom(offeringRenderer{node: errors.New("sysfs unreadable")}); err == nil {
		t.Error("a failure to find the render node was taken as no render node")
	}
}
