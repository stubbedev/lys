package settings

import "github.com/stubbedev/lys/desktop/config"

var optionalModuleTools = map[config.BarModule]func(parts) bool{
	config.ModuleTreeman: func(p parts) bool { return p.treeman },
}

func unlistedOptional(cfg *config.Config, installed parts, id string) bool {
	m := config.BarModule(id)
	tool, optional := optionalModuleTools[m]
	if !optional || tool(installed) {
		return false
	}
	return cfg == nil || !layoutsHold(cfg.Bar.Layout, m)
}
