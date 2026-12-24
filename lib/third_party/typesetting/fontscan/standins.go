package fontscan

import (
	"slices"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

const systemUI = "system-ui"

func isGenericKeyword(family string) bool { return family == systemUI || isGenericFamily(family) }

// StandIns returns the families, normalized and best first, that
// fontconfig's rules draw text set in family with when it is not installed:
// those of the same metrics, and the names of the same design, but none that
// is only of the same generic family. For the keywords cursive and fantasy
// they are the families the rules prefer of that kind. The generic, the first
// of serif, sans-serif and monospace the rules file family or a stand-in
// under, is returned beside them, and is empty for a family they do not know.
func StandIns(family string) (families []string, generic string) {
	list := newFamilyList([]string{family})
	for _, sub := range substitutions() {
		if _, named := sub.test.(familyEquals); !named {
			continue
		}
		at := slices.IndexFunc(sub.additionalFamilies, isGenericKeyword)
		if at < 0 {
			list.execute(sub, 0)
			continue
		}
		switch keyword := sub.additionalFamilies[at]; keyword {
		case Serif, SansSerif, Monospace:
			if generic == "" && sub.test.test(list, 0) >= 0 {
				generic = keyword
			}
		}
	}
	own := font.NormalizeFamily(family)
	for _, f := range list {
		if f.family != own && !slices.Contains(families, f.family) {
			families = append(families, f.family)
		}
	}
	return families, generic
}
