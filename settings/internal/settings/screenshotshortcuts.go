package settings

import "github.com/stubbedev/lys/desktop/config"

const screenshotShortcutsKey = "settings-screenshot-shortcuts"

type screenshotCapture struct{ command, key string }

var screenshotCaptures = []screenshotCapture{
	{config.ScreenshotRegion.Command(), "settings-action-capture-region"},
	{config.ScreenshotOutput.Command(), "settings-action-capture-output"},
	{config.ScreenshotWindow.Command(), "settings-action-capture-window"},
	{config.ScreenReadText.Command(), "settings-action-capture-text"},
	{config.ScreenReadQR.Command(), "settings-action-capture-qr"},
}

func (c screenshotCapture) bind() string { return execAction + " " + c.command }

func screenshotShortcutsRow() rowSpec {
	return wmField(bindsKey, withKey(screenshotShortcutsKey), func(r *rowSpec) {
		r.action = true
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			recorders := make([]bindRecorder, len(screenshotCaptures))
			for i, c := range screenshotCaptures {
				recorders[i] = bindRecorder{action: c.bind(), key: c.key}
			}
			return newBindRecorders(k, slotOf[[]map[string]any](s), recorders)
		}
	})
}
