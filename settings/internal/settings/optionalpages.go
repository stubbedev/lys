package settings

import "github.com/stubbedev/lys/desktop/config"

var optionalModuleTools = map[config.BarModule]func(parts) bool{
	config.ModuleTreeman: func(p parts) bool { return p.treeman },
}

func unlistedOptional(cfg *config.Config, installed parts, m config.BarModule) bool {
	tool, optional := optionalModuleTools[m]
	if !optional || tool(installed) {
		return false
	}
	return cfg == nil || !layoutsHold(cfg.Bar.Layout, m)
}
