package drm

import (
	"fmt"

	kdrm "github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
)

var _ backend.ContentTyped = (*Output)(nil)

var contentTypeEnums = [...]string{wmipc.ContentNone: "No Data", wmipc.ContentPhoto: "Photo", wmipc.ContentVideo: "Cinema", wmipc.ContentGame: "Game"}

func (o *Output) SetContentType(t wmipc.ContentType) {
	if _, ok := o.connector.props[kdrm.PropContentType]; !ok || t == o.contentType || int(t) >= len(contentTypeEnums) {
		return
	}
	o.contentType, o.contentDirty = t, true
}

func (o *Output) addContentType(r *kdrm.Request) {
	p, ok := o.connector.props[kdrm.PropContentType]
	if !ok || !o.contentDirty && o.kms == kmsFlip {
		return
	}
	info, err := o.b.dev.PropertyInfo(p.ID)
	if err != nil {
		o.contentDirty = false
		o.b.report(fmt.Errorf("drm: the %s property of %s: %w", kdrm.PropContentType, o.Name(), err))
		return
	}
	if v, ok := info.Enums[contentTypeEnums[o.contentType]]; ok {
		o.setConnectors(r, kdrm.PropContentType, v)
	}
}
