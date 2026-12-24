package drm

// The properties of a plane. PropCRTCID is a connector's too.
const (
	PropType           = "type"
	PropFBID           = "FB_ID"
	PropCRTCID         = "CRTC_ID"
	PropSrcX           = "SRC_X"
	PropSrcY           = "SRC_Y"
	PropSrcW           = "SRC_W"
	PropSrcH           = "SRC_H"
	PropCRTCX          = "CRTC_X"
	PropCRTCY          = "CRTC_Y"
	PropCRTCW          = "CRTC_W"
	PropCRTCH          = "CRTC_H"
	PropDamageClips    = "FB_DAMAGE_CLIPS"
	PropInFence        = "IN_FENCE_FD"
	PropInFormats      = "IN_FORMATS"
	PropInFormatsAsync = "IN_FORMATS_ASYNC"
	PropZPos           = "zpos"
	PropHotspotX       = "HOTSPOT_X"
	PropHotspotY       = "HOTSPOT_Y"
	PropColorEncoding  = "COLOR_ENCODING"
	PropColorRange     = "COLOR_RANGE"
)

// The properties of a CRTC.
const (
	PropActive      = "ACTIVE"
	PropModeID      = "MODE_ID"
	PropGammaLUT    = "GAMMA_LUT"
	PropDegammaLUT  = "DEGAMMA_LUT"
	PropColorMatrix = "CTM"
	PropVRREnabled  = "VRR_ENABLED"
)

// The properties of a connector.
const (
	PropEDID             = "EDID"
	PropNonDesktop       = "non-desktop"
	PropLinkStatus       = "link-status"
	PropPanelOrientation = "panel orientation"
	PropTile             = "TILE"
	PropVRRCapable       = "vrr_capable"
	PropContentType      = "content type"
	PropMaxBPC           = "max bpc"
	PropColorspace       = "Colorspace"
	PropHDRMetadata      = "HDR_OUTPUT_METADATA"
)

// The enumerators of PropType.
const (
	PlanePrimary = "Primary"
	PlaneOverlay = "Overlay"
	PlaneCursor  = "Cursor"
)
