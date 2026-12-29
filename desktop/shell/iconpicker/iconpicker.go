// Package iconpicker has somebody choose an icon for a thing of theirs, an emoji
// or one of the symbolic icons, and shows it.
package iconpicker

import (
	"strings"

	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// symbols are the symbolic icons to choose from.
var symbols = []string{
	symbolic.FileText, symbolic.Folder, symbolic.Bookmark, symbolic.Flag, symbolic.Tag, symbolic.Pin, symbolic.House, symbolic.MapPin,
	symbolic.Calendar, symbolic.Clock, symbolic.Timer, symbolic.Bell, symbolic.ListChecks, symbolic.Pencil, symbolic.Highlighter, symbolic.Presentation,
	symbolic.User, symbolic.Users, symbolic.Mail, symbolic.MessageCircle, symbolic.Smile, symbolic.Cat, symbolic.Leaf, symbolic.Droplet,
	symbolic.Sun, symbolic.Moon, symbolic.Cloud, symbolic.Snowflake, symbolic.Umbrella, symbolic.Rainbow, symbolic.Coffee, symbolic.Wine,
	symbolic.Car, symbolic.Plane, symbolic.Rocket, symbolic.Bed, symbolic.Camera, symbolic.Image, symbolic.Film, symbolic.Music,
	symbolic.Headphones, symbolic.Palette, symbolic.Code, symbolic.Terminal, symbolic.Laptop, symbolic.Smartphone, symbolic.Globe, symbolic.Zap,
	symbolic.CreditCard, symbolic.Calculator, symbolic.KeyRound, symbolic.Lock, symbolic.Archive, symbolic.Dices, symbolic.Gamepad2, symbolic.PieChart,
}
