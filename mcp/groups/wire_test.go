package groups

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

var snakeCase = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

func checkWireKeys(t *testing.T, typ reflect.Type, seen map[reflect.Type]bool) {
	t.Helper()
	for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array || typ.Kind() == reflect.Map {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || seen[typ] || typ.PkgPath() == "time" {
		return
	}
	seen[typ] = true
	for field := range typ.Fields() {
		if !field.IsExported() {
			continue
		}
		if field.Anonymous {
			checkWireKeys(t, field.Type, seen)
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if !snakeCase.MatchString(name) {
			t.Errorf("%s.%s is sent as %q, want a snake_case json tag", typ, field.Name, name)
		}
		checkWireKeys(t, field.Type, seen)
	}
}

func TestToolOutputTypesUseSnakeCaseKeys(t *testing.T) {
	seen := map[reflect.Type]bool{}
	for _, v := range []any{
		mailapi.Account{},
		mailapi.Folder{},
		mailapi.Summary{},
		mailapi.Envelope{},
		mailapi.Body{},
		mailapi.Identity{},
		mailapi.Saved{},
		mailapi.Resumed{},
		mcp.Page[mailapi.Summary]{},
		NotificationRow{},
		playerRow{},
		pulse.DeviceState{},
		audioStatus{},
		chargeRow{},
		clipboardipc.Entry{},
		launcherbus.Row{},
		launcherbus.Result{},
		trayipc.Item{},
		trayipc.Entry{},
	} {
		checkWireKeys(t, reflect.TypeOf(v), seen)
	}
}
