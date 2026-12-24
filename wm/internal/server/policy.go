package server

import (
	"slices"

	scm "github.com/stubbedev/lys/wm/internal/protocol/server/colormanagement"
	sct "github.com/stubbedev/lys/wm/internal/protocol/server/committiming"
	scs "github.com/stubbedev/lys/wm/internal/protocol/server/cursorshape"
	sedc "github.com/stubbedev/lys/wm/internal/protocol/server/extdatacontrol"
	sftl "github.com/stubbedev/lys/wm/internal/protocol/server/extforeigntoplevellist"
	sicc "github.com/stubbedev/lys/wm/internal/protocol/server/extimagecopycapture"
	sel "github.com/stubbedev/lys/wm/internal/protocol/server/extsessionlock"
	sws "github.com/stubbedev/lys/wm/internal/protocol/server/extworkspace"
	sff "github.com/stubbedev/lys/wm/internal/protocol/server/fifo"
	shc "github.com/stubbedev/lys/wm/internal/protocol/server/hyprlandctmcontrol"
	shfg "github.com/stubbedev/lys/wm/internal/protocol/server/hyprlandfocusgrab"
	shte "github.com/stubbedev/lys/wm/internal/protocol/server/hyprlandtoplevelexport"
	sim "github.com/stubbedev/lys/wm/internal/protocol/server/inputmethod"
	sld "github.com/stubbedev/lys/wm/internal/protocol/server/linuxdmabuf"
	sls "github.com/stubbedev/lys/wm/internal/protocol/server/linuxdrmsyncobj"
	slch "github.com/stubbedev/lys/wm/internal/protocol/server/lyscapturehint"
	sle "github.com/stubbedev/lys/wm/internal/protocol/server/lysescape"
	slvt "github.com/stubbedev/lys/wm/internal/protocol/server/lysvirtualtouch"
	spw "github.com/stubbedev/lys/wm/internal/protocol/server/pointerwarp"
	spt "github.com/stubbedev/lys/wm/internal/protocol/server/presentationtime"
	sps "github.com/stubbedev/lys/wm/internal/protocol/server/primaryselection"
	swsec "github.com/stubbedev/lys/wm/internal/protocol/server/securitycontext"
	sspb "github.com/stubbedev/lys/wm/internal/protocol/server/singlepixelbuffer"
	ssb "github.com/stubbedev/lys/wm/internal/protocol/server/systembell"
	stb "github.com/stubbedev/lys/wm/internal/protocol/server/tablet"
	stix "github.com/stubbedev/lys/wm/internal/protocol/server/textinput"
	stiv1 "github.com/stubbedev/lys/wm/internal/protocol/server/textinputv1"
	svk "github.com/stubbedev/lys/wm/internal/protocol/server/virtualkeyboard"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	swdc "github.com/stubbedev/lys/wm/internal/protocol/server/wlrdatacontrol"
	swft "github.com/stubbedev/lys/wm/internal/protocol/server/wlrforeigntoplevel"
	swgc "github.com/stubbedev/lys/wm/internal/protocol/server/wlrgammacontrol"
	swlr "github.com/stubbedev/lys/wm/internal/protocol/server/wlrlayershell"
	swom "github.com/stubbedev/lys/wm/internal/protocol/server/wlroutputmanagement"
	swop "github.com/stubbedev/lys/wm/internal/protocol/server/wlroutputpower"
	swsc "github.com/stubbedev/lys/wm/internal/protocol/server/wlrscreencopy"
	svp "github.com/stubbedev/lys/wm/internal/protocol/server/wlrvirtualpointer"
	sxa "github.com/stubbedev/lys/wm/internal/protocol/server/xdgactivation"
	sxf1 "github.com/stubbedev/lys/wm/internal/protocol/server/xdgforeignv1"
	sxf2 "github.com/stubbedev/lys/wm/internal/protocol/server/xdgforeignv2"
	sxdg "github.com/stubbedev/lys/wm/internal/protocol/server/xdgshell"
	sxtd "github.com/stubbedev/lys/wm/internal/protocol/server/xdgtopleveldrag"
	sxti "github.com/stubbedev/lys/wm/internal/protocol/server/xdgtoplevelicon"
	sxtt "github.com/stubbedev/lys/wm/internal/protocol/server/xdgtopleveltag"
	sxs "github.com/stubbedev/lys/wm/internal/protocol/server/xwaylandshell"
	sxh "github.com/stubbedev/lys/wm/internal/protocol/server/xxhotkey"
	"github.com/stubbedev/lys/wm/internal/wire"
)

type objectClass uint8

const (
	classJournal objectClass = iota
	classRefused
	classInert
	classGone
)

type requestClass uint8

const (
	requestLatest requestClass = iota
	requestLatestKeyed
	requestAppend
	requestCount
	requestDropped
	requestCreate
	requestDestructor
)

type objectPolicy struct {
	class    objectClass
	retire   []string
	requests []requestClass
}

var refused = map[string]string{
	sel.ExtSessionLockV1Interface.Name:        "it holds the session lock",
	sel.ExtSessionLockSurfaceV1Interface.Name: "it holds the session lock",
	sw.WlShellSurfaceInterface.Name:           "it uses wl_shell",
	swsec.WpSecurityContextV1Interface.Name:   "it holds a sandbox listener",
	sxf1.ZxdgExportedV1Interface.Name:         "it exports a window across clients",
	sxf2.ZxdgExportedV2Interface.Name:         "it exports a window across clients",
	sxf1.ZxdgImportedV1Interface.Name:         "it imports a window across clients",
	sxf2.ZxdgImportedV2Interface.Name:         "it imports a window across clients",
}

var retired = map[string][]string{
	shte.HyprlandToplevelExportFrameV1Interface.Name:      {"failed"},
	sxh.XxHotkeyV1Interface.Name:                          {"revoked"},
	shfg.HyprlandFocusGrabV1Interface.Name:                {"cleared"},
	sedc.ExtDataControlOfferV1Interface.Name:              {},
	sftl.ExtForeignToplevelHandleV1Interface.Name:         {"closed"},
	sicc.ExtImageCopyCaptureCursorSessionV1Interface.Name: {},
	sicc.ExtImageCopyCaptureFrameV1Interface.Name:         {"failed"},
	sicc.ExtImageCopyCaptureSessionV1Interface.Name:       {"stopped"},
	sws.ExtWorkspaceGroupHandleV1Interface.Name:           {"removed"},
	sws.ExtWorkspaceHandleV1Interface.Name:                {"removed"},
	sw.WlDataOfferInterface.Name:                          {},
	sxa.XdgActivationTokenV1Interface.Name:                {},
	sxdg.XdgPopupInterface.Name:                           {"popup_done"},
	sxtd.XdgToplevelDragV1Interface.Name:                  {},
	swdc.ZwlrDataControlOfferV1Interface.Name:             {},
	swft.ZwlrForeignToplevelHandleV1Interface.Name:        {"closed"},
	swgc.ZwlrGammaControlV1Interface.Name:                 {"failed"},
	swom.ZwlrOutputConfigurationHeadV1Interface.Name:      {},
	swom.ZwlrOutputConfigurationV1Interface.Name:          {"cancelled"},
	swom.ZwlrOutputHeadV1Interface.Name:                   {"finished"},
	swom.ZwlrOutputModeV1Interface.Name:                   {"finished"},
	swop.ZwlrOutputPowerV1Interface.Name:                  {"failed"},
	swsc.ZwlrScreencopyFrameV1Interface.Name:              {"failed"},
	sim.ZwpInputMethodKeyboardGrabV2Interface.Name:        {},
	sim.ZwpInputMethodV2Interface.Name:                    {"unavailable"},
	sim.ZwpInputPopupSurfaceV2Interface.Name:              {},
	sld.ZwpLinuxBufferParamsV1Interface.Name:              {"failed"},
	sps.ZwpPrimarySelectionOfferV1Interface.Name:          {},
	stb.ZwpTabletPadDialV2Interface.Name:                  {},
	stb.ZwpTabletPadGroupV2Interface.Name:                 {},
	stb.ZwpTabletPadRingV2Interface.Name:                  {},
	stb.ZwpTabletPadStripV2Interface.Name:                 {},
	stb.ZwpTabletPadV2Interface.Name:                      {"removed"},
	stb.ZwpTabletToolV2Interface.Name:                     {"removed"},
	stb.ZwpTabletV2Interface.Name:                         {"removed"},
}

var gone = map[string][]string{
	sw.WlCallbackInterface.Name:                {"done"},
	spt.WpPresentationFeedbackInterface.Name:   {"discarded"},
	scm.WpImageDescriptionInfoV1Interface.Name: {"done"},
}

var retireAlways = map[string][]string{
	sedc.ExtDataControlDeviceV1Interface.Name:     {"selection", "primary_selection"},
	sw.WlDataDeviceInterface.Name:                 {"selection"},
	swdc.ZwlrDataControlDeviceV1Interface.Name:    {"selection", "primary_selection"},
	sps.ZwpPrimarySelectionDeviceV1Interface.Name: {"selection"},
}

var dropped = map[string][]string{
	sxs.XwaylandSurfaceV1Interface.Name:                   {"set_serial"},
	shte.HyprlandToplevelExportManagerV1Interface.Name:    {"capture_toplevel", "capture_toplevel_with_wlr_toplevel_handle"},
	sftl.ExtForeignToplevelListV1Interface.Name:           {"stop"},
	sicc.ExtImageCopyCaptureManagerV1Interface.Name:       {"create_session", "create_pointer_cursor_session"},
	sws.ExtWorkspaceManagerV1Interface.Name:               {"commit", "stop"},
	sw.WlDataDeviceInterface.Name:                         {"start_drag"},
	sw.WlDisplayInterface.Name:                            {"sync"},
	sw.WlFixesInterface.Name:                              {"destroy_registry", "ack_global_remove"},
	sw.WlPointerInterface.Name:                            {"set_cursor"},
	sw.WlShmInterface.Name:                                {"create_pool"},
	sxtd.XdgToplevelDragManagerV1Interface.Name:           {"get_xdg_toplevel_drag"},
	sxtd.XdgToplevelDragV1Interface.Name:                  {"attach"},
	swsec.WpSecurityContextManagerV1Interface.Name:        {"create_listener"},
	sw.WlShmPoolInterface.Name:                            {"create_buffer", "resize"},
	sw.WlSubsurfaceInterface.Name:                         {"place_above", "place_below"},
	sw.WlSurfaceInterface.Name:                            {"attach", "damage", "frame", "set_opaque_region", "set_input_region", "commit", "set_buffer_transform", "set_buffer_scale", "damage_buffer", "offset", "get_release"},
	sct.WpCommitTimerV1Interface.Name:                     {"set_timestamp"},
	scs.WpCursorShapeDeviceV1Interface.Name:               {"set_shape"},
	sff.WpFifoV1Interface.Name:                            {"set_barrier", "wait_barrier"},
	scm.WpImageDescriptionV1Interface.Name:                {"get_information"},
	sls.WpLinuxDrmSyncobjSurfaceV1Interface.Name:          {"set_acquire_point", "set_release_point"},
	spw.WpPointerWarpV1Interface.Name:                     {"warp_pointer"},
	spt.WpPresentationInterface.Name:                      {"feedback"},
	sspb.WpSinglePixelBufferManagerV1Interface.Name:       {"create_u32_rgba_buffer"},
	sxa.XdgActivationV1Interface.Name:                     {"get_activation_token", "activate"},
	sxh.XxHotkeyManagerV1Interface.Name:                   {"create_hotkey"},
	sxdg.XdgSurfaceInterface.Name:                         {"get_popup", "ack_configure"},
	ssb.XdgSystemBellV1Interface.Name:                     {"ring"},
	sxdg.XdgToplevelInterface.Name:                        {"show_window_menu", "move", "resize", "set_minimized"},
	sxdg.XdgWmBaseInterface.Name:                          {"pong"},
	swft.ZwlrForeignToplevelManagerV1Interface.Name:       {"stop"},
	swgc.ZwlrGammaControlManagerV1Interface.Name:          {"get_gamma_control"},
	swlr.ZwlrLayerSurfaceV1Interface.Name:                 {"get_popup", "ack_configure"},
	swom.ZwlrOutputManagerV1Interface.Name:                {"create_configuration", "stop"},
	swop.ZwlrOutputPowerManagerV1Interface.Name:           {"get_output_power"},
	swsc.ZwlrScreencopyManagerV1Interface.Name:            {"capture_output", "capture_output_region"},
	svp.ZwlrVirtualPointerV1Interface.Name:                {"motion", "motion_absolute", "button", "axis", "frame", "axis_source", "axis_stop", "axis_discrete"},
	sim.ZwpInputMethodManagerV2Interface.Name:             {"get_input_method"},
	sld.ZwpLinuxDmabufV1Interface.Name:                    {"create_params"},
	stb.ZwpTabletToolV2Interface.Name:                     {"set_cursor"},
	stiv1.ZwpTextInputV1Interface.Name:                    {"reset", "invoke_action"},
	svk.ZwpVirtualKeyboardV1Interface.Name:                {"key", "modifiers"},
	slvt.LysVirtualTouchV1Interface.Name:                  {"down", "motion", "up", "cancel", "frame"},
	slch.LysCaptureHintManagerV1Interface.Name:            {"oneshot_session", "oneshot_screencopy"},
	sws.ExtWorkspaceGroupHandleV1Interface.Name:           {"create_workspace"},
	sicc.ExtImageCopyCaptureSessionV1Interface.Name:       {"create_frame"},
	sicc.ExtImageCopyCaptureCursorSessionV1Interface.Name: {"get_capture_session"},
	swom.ZwlrOutputConfigurationV1Interface.Name:          {"enable_head", "disable_head", "apply", "test"},
}

var appended = map[string][]string{
	sedc.ExtDataControlSourceV1Interface.Name:     {"offer"},
	sle.LysPressWatchV1Interface.Name:             {"ignore"},
	sw.WlDataSourceInterface.Name:                 {"offer"},
	sw.WlRegionInterface.Name:                     {"add", "subtract"},
	sxti.XdgToplevelIconV1Interface.Name:          {"add_buffer"},
	swdc.ZwlrDataControlSourceV1Interface.Name:    {"offer"},
	sps.ZwpPrimarySelectionSourceV1Interface.Name: {"offer"},
}

var keyed = map[string][]string{
	sxtt.XdgToplevelTagManagerV1Interface.Name:    {"set_toplevel_tag", "set_toplevel_description"},
	shc.HyprlandCtmControlManagerV1Interface.Name: {"set_ctm_for_output"},
	sxti.XdgToplevelIconManagerV1Interface.Name:   {"set_icon"},
}

var counted = map[string][]string{
	stix.ZwpTextInputV3Interface.Name: {"commit"},
}

var dropEvents = map[string][]string{
	sw.WlRegistryInterface.Name:            {"global"},
	sw.WlShmInterface.Name:                 {"format"},
	sw.WlSurfaceInterface.Name:             {"enter"},
	scm.WpImageDescriptionV1Interface.Name: {"ready", "ready2"},
	sld.ZwpLinuxDmabufV1Interface.Name:     {"format", "modifier"},
}

func policyOf(iface *wire.Interface) *objectPolicy {
	p := &objectPolicy{requests: make([]requestClass, len(iface.Requests))}
	name := iface.Name
	switch {
	case refused[name] != "":
		p.class = classRefused
	case retired[name] != nil:
		p.class, p.retire = classInert, retired[name]
	case gone[name] != nil:
		p.class, p.retire = classGone, gone[name]
	default:
		p.retire = retireAlways[name]
	}
	for i, spec := range iface.Requests {
		p.requests[i] = classify(name, spec)
	}
	return p
}

func classify(name string, spec wire.MessageSpec) requestClass {
	has := func(table map[string][]string) bool { return slices.Contains(table[name], spec.Name) }
	switch {
	case has(dropped):
		return requestDropped
	case spec.Destructor:
		return requestDestructor
	case has(appended):
		return requestAppend
	case has(keyed):
		return requestLatestKeyed
	case has(counted):
		return requestCount
	}
	for _, a := range spec.Args {
		if a.Type == wire.ArgNewID {
			return requestCreate
		}
	}
	return requestLatest
}
