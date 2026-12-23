package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

type privacyResource struct {
	table  permissions.Table
	device string
	key    string
	icon   string
	core   bool
}

var (
	cameraResource     = privacyResource{table: permissions.Devices, device: "camera", key: "settings-privacy-resource-camera", icon: symbolic.Webcam, core: true}
	microphoneResource = privacyResource{table: permissions.Devices, device: "microphone", key: "settings-privacy-resource-microphone", icon: symbolic.Mic, core: true}
	screenResource     = privacyResource{table: permissions.ScreenCast, key: "settings-privacy-table-screencast", icon: symbolic.Monitor, core: true}
	privacyResources   = []privacyResource{
		cameraResource,
		microphoneResource,
		{table: permissions.Devices, device: "speakers", key: "settings-privacy-resource-speakers", icon: symbolic.Speaker},
		{table: permissions.Devices, key: "settings-privacy-table-devices", icon: symbolic.Headset},
		screenResource,
		{table: permissions.Location, key: "settings-privacy-table-location", icon: symbolic.Globe, core: true},
		{table: permissions.Screenshot, key: "settings-privacy-table-screenshot", icon: symbolic.Camera},
		{table: permissions.RemoteDesktop, key: "settings-privacy-table-remote-desktop", icon: symbolic.Laptop},
		{table: permissions.InputCapture, key: "settings-privacy-table-input-capture", icon: symbolic.Mouse},
		{table: permissions.Shortcuts, key: "settings-privacy-table-global-shortcuts", icon: symbolic.Keyboard},
		{table: permissions.Background, key: "settings-privacy-table-background", icon: symbolic.Layers},
		{table: permissions.Notifications, key: "settings-privacy-table-notifications", icon: symbolic.Bell},
		{table: permissions.USB, key: "settings-privacy-table-usb", icon: symbolic.USB},
		{table: permissions.Wallpaper, key: "settings-privacy-table-wallpaper", icon: symbolic.Image},
		{table: permissions.Inhibit, key: "settings-privacy-table-inhibit", icon: symbolic.Coffee},
		{table: permissions.GameMode, key: "settings-privacy-table-gamemode", icon: symbolic.Gamepad2},
		{table: permissions.Realtime, key: "settings-privacy-table-realtime", icon: symbolic.CPU},
	}
)

func resourceOf(g permissions.Grant) (privacyResource, bool) {
	i := slices.IndexFunc(privacyResources, func(r privacyResource) bool {
		return r.table == g.Table && (r.device == "" || r.device == g.ID)
	})
	if i < 0 {
		return privacyResource{}, false
	}
	return privacyResources[i], true
}

type heldGrant struct {
	app   string
	grant permissions.Grant
}

func resourceGrants(apps []permissions.App, r privacyResource) []heldGrant {
	var out []heldGrant
	for _, app := range apps {
		for _, g := range app.Grants {
			if of, ok := resourceOf(g); ok && of == r {
				out = append(out, heldGrant{app: app.ID, grant: g})
			}
		}
	}
	return out
}

func countApps(held []heldGrant) int64 {
	var apps []string
	for _, h := range held {
		if !slices.Contains(apps, h.app) {
			apps = append(apps, h.app)
		}
	}
	return int64(len(apps))
}
