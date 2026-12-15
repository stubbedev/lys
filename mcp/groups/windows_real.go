package groups

import (
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/lib/wmipc"
)

type RealWMImpl struct{}

func (RealWMImpl) Outputs() ([]wmipc.Output, error)          { return lyswm.Outputs() }
func (RealWMImpl) Workspaces() ([]wmipc.Workspace, error)    { return lyswm.Workspaces() }
func (RealWMImpl) Windows() ([]wmipc.Window, error)          { return lyswm.Windows() }
func (RealWMImpl) ActiveWindow() (wmipc.Window, bool, error) { return lyswm.ActiveWindow() }
func (RealWMImpl) Dispatch(action string) error              { return lyswm.Dispatch(action) }
func (RealWMImpl) Binds() ([]wmipc.Bind, error)              { return lyswm.Binds() }
