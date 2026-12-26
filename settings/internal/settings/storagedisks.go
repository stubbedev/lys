package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
)

const storageMountPath = "modules.storage.mount-point"

// mountPointSlot is the mount points at at, written as a list however the
// config spells a single one.
func mountPointSlot(at valuePlace) slot[[]string] {
	return mapped(slotOf[config.StorageMountPoint](at),
		func(m config.StorageMountPoint) ([]string, error) { return m.Paths, nil },
		func(paths []string) (config.StorageMountPoint, error) {
			return config.StorageMountPoint{Paths: paths, Multiple: true}, nil
		})
}

var mountPoints = checklistRow(checklistSpec{
	readingKey: "settings-storage-reading", reloadKey: "settings-storage-reload",
	missingKey: "settings-storage-not-mounted", emptyKey: "settings-storage-none",
	icon: symbolic.HardDrive, keepOne: true, slot: mountPointSlot,
	read: func(k *kit) checkListing {
		t := locale.T()
		disks := k.disks()
		items := make([]checkItem, len(disks))
		for i, d := range disks {
			items[i] = checkItem{value: d.MountPoint, detail: t.Get("settings-storage-disk-usage",
				i18n.Str("used", t.ByteSize(d.UsedBytes)), i18n.Str("size", t.ByteSize(d.TotalBytes)), i18n.Str("filesystem", d.Filesystem))}
		}
		return checkListing{items: items}
	},
})
