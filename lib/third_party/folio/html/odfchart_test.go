package html

import (
	"fmt"
	"image/color"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// odfChartNS declares the namespaces a chart object's content uses.
const odfChartNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
	`xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:chart="urn:oasis:names:tc:opendocument:xmlns:chart:1.0" ` +
	`xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" xmlns:xlink="http://www.w3.org/1999/xlink" ` +
	`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"`

// odfChartSpec is a chart object: its class, its chart styles' chart
// properties by name, its plot area's style, its axes, series and own
// table, each as markup.
type odfChartSpec struct {
	class, styles, axes, series, table, title string
}

// content is the chart object's content part.
func (s odfChartSpec) content() string {
	return `<office:document-content ` + odfChartNS + `><office:automatic-styles>` + s.styles + `</office:automatic-styles><office:body><office:chart>` +
		s.element() + `</office:chart></office:body></office:document-content>`
}

// element is the chart element.
func (s odfChartSpec) element() string {
	class := ""
	if s.class != "" {
		class = ` chart:class="chart:` + s.class + `"`
	}
	return `<chart:chart svg:width="4in" svg:height="3in"` + class + `>` + s.title + `<chart:legend chart:legend-position="bottom"/>` +
		`<chart:plot-area chart:style-name="plot">` + s.axes + s.series + `</chart:plot-area>` + s.table + `</chart:chart>`
}

// chartStyle is a chart style named name of chart properties props and
// graphic properties graphic.
func chartStyle(name, props, graphic string) string {
	return `<style:style style:name="` + name + `" style:family="chart"><style:chart-properties ` + props + `/><style:graphic-properties ` + graphic + `/></style:style>`
}

// localTable is a chart's own table: a header row naming each column of
// cols, and a row for each category, its text first, then each column's
// value (none for NaN).
func localTable(names, cats []string, cols ...[]float64) string {
	var b strings.Builder
	b.WriteString(`<table:table table:name="local-table"><table:table-header-rows><table:table-row><table:table-cell/>`)
	for _, n := range names {
		b.WriteString(`<table:table-cell office:value-type="string"><text:p>` + n + `</text:p></table:table-cell>`)
	}
	b.WriteString(`</table:table-row></table:table-header-rows><table:table-rows>`)
	for i, cat := range cats {
		b.WriteString(`<table:table-row><table:table-cell office:value-type="string"><text:p>` + cat + `</text:p></table:table-cell>`)
		for _, col := range cols {
			if math.IsNaN(col[i]) {
				b.WriteString(`<table:table-cell/>`)
				continue
			}
			v := strconv.FormatFloat(col[i], 'g', -1, 64)
			b.WriteString(`<table:table-cell office:value-type="float" office:value="` + v + `"><text:p>` + v + `</text:p></table:table-cell>`)
		}
		b.WriteString(`</table:table-row>`)
	}
	b.WriteString(`</table:table-rows></table:table>`)
	return b.String()
}

// column is the address of column col (A for 0) of rows from to to of
// the own table.
func column(col, from, to int) string {
	c := string(rune('A' + col))
	return fmt.Sprintf("local-table.$%s$%d:.$%s$%d", c, from, c, to)
}

// odfSeries is a series over column col of rows 2 to rows+1, its label
// the column's header, styled style, with the extra markup inner.
func odfSeries(col, rows int, style, inner string) string {
	s := ""
	if style != "" {
		s = ` chart:style-name="` + style + `"`
	}
	return `<chart:series chart:values-cell-range-address="` + column(col, 2, rows+1) + `" chart:label-cell-address="local-table.$` +
		string(rune('A'+col)) + `$1"` + s + `>` + inner + `</chart:series>`
}

// barSpec is a column chart of North (1, 2, 3, 4, in green) and South
// (palette), over Q1 to Q4, titled Sales and subtitled 2026, its value
// axis gridded from 0 to 5.
func barSpec() odfChartSpec {
	return odfChartSpec{
		class:  "bar",
		title:  `<chart:title><text:p>Sales</text:p></chart:title><chart:subtitle><text:p>2026</text:p></chart:subtitle>`,
		styles: chartStyle("plot", ``, ``) + chartStyle("yax", `chart:minimum="0" chart:maximum="5"`, ``) + chartStyle("north", ``, `draw:fill-color="#00aa00"`),
		axes: `<chart:axis chart:dimension="x" chart:name="primary-x"><chart:categories table:cell-range-address="` + column(0, 2, 5) + `"/></chart:axis>` +
			`<chart:axis chart:dimension="y" chart:name="primary-y" chart:style-name="yax"><chart:grid chart:class="major"/></chart:axis>`,
		series: odfSeries(1, 4, "north", "") + odfSeries(2, 4, "", ""),
		table:  localTable([]string{"North", "South"}, quarters, []float64{1, 2, 3, 4}, []float64{4, math.NaN(), 2, 1}),
	}
}

// readSpec reads the chart s describes.
func readSpec(t *testing.T, s odfChartSpec) (chart, error) {
	t.Helper()
	root, err := parseMixed([]byte(s.content()))
	if err != nil {
		t.Fatal(err)
	}
	return readODFChart(root.child("body").child("chart").child("chart"), readODFStyles(root))
}

// An OpenDocument chart reads from its own table: its title and
// subtitle, legend, categories, each series' name, values and colour
// (its style's, else LibreOffice's palette), and its value axis.
func TestAnODFChartReadsItsOwnTable(t *testing.T) {
	c, err := readSpec(t, barSpec())
	if err != nil {
		t.Fatal(err)
	}
	if c.title != "Sales\n2026" || c.legend != "b" || len(c.plots) != 1 {
		t.Fatalf("the chart reads %+v", c)
	}
	p := c.plots[0]
	if p.kind != "bar" || p.grouping != "clustered" || p.horiz || len(p.series) != 2 {
		t.Fatalf("the plot reads %+v", p)
	}
	north, south := p.series[0], p.series[1]
	if north.name != "North" || !slices.Equal(north.cats, quarters) || !slices.Equal(north.vals, []float64{1, 2, 3, 4}) || north.color != "#00aa00" {
		t.Errorf("North reads %+v", north)
	}
	if south.name != "South" || south.color != odfChartPalette[1] || len(south.vals) != 4 || !math.IsNaN(south.vals[1]) || south.vals[3] != 1 {
		t.Errorf("South reads %+v", south)
	}
	if c.axis.min == nil || *c.axis.min != 0 || c.axis.max == nil || *c.axis.max != 5 || !c.axis.gridlines {
		t.Errorf("the value axis reads %+v", c.axis)
	}
}

// A chart over a spreadsheet's cells names them, not its own table; its
// series' values, names and categories are read from its own table by
// place: categories first, then a column a series.
func TestAnODFChartOverSheetCellsReadsItsTableByPlace(t *testing.T) {
	s := barSpec()
	s.axes = `<chart:axis chart:dimension="x" chart:name="primary-x"><chart:categories table:cell-range-address="Sheet1.$A$2:.$A$5"/></chart:axis>`
	s.series = `<chart:series chart:values-cell-range-address="Sheet1.$B$2:.$B$5" chart:label-cell-address="Sheet1.$B$1"/>` +
		`<chart:series chart:values-cell-range-address="'Sheet 1'.$C$2:'Sheet 1'.$C$5" chart:label-cell-address="'Sheet 1'.$C$1"/>`
	c, err := readSpec(t, s)
	if err != nil {
		t.Fatal(err)
	}
	ss := c.plots[0].series
	if ss[0].name != "North" || !slices.Equal(ss[0].vals, []float64{1, 2, 3, 4}) || !slices.Equal(ss[0].cats, quarters) {
		t.Errorf("the first series reads %+v", ss[0])
	}
	if ss[1].name != "South" || ss[1].vals[0] != 4 || ss[1].vals[3] != 1 {
		t.Errorf("the second series reads %+v", ss[1])
	}
}

// Each chart class reads as the kind of plot it draws as, with what it
// sets: stacking, bars across, a pie's colours by point and first
// angle, a ring's hole, a scatter's x values, a bubble's x and y values
// and sizes, a filled radar, and a stock chart's series in the order
// the renderer draws them.
func TestODFChartClassesReadAsTheirPlots(t *testing.T) {
	cats := []string{"a", "b", "c"}
	table := localTable([]string{"S1", "S2", "S3", "S4"}, cats, []float64{1, 2, 3}, []float64{4, 5, 6}, []float64{7, 8, 9}, []float64{10, 11, 12})
	for _, tc := range []struct {
		class, props, series string
		check                func(t *testing.T, p chartPlot)
	}{
		{"bar", `chart:vertical="true" chart:percentage="true"`, odfSeries(1, 3, "", ""), func(t *testing.T, p chartPlot) {
			if p.kind != "bar" || !p.horiz || p.grouping != "percentStacked" {
				t.Errorf("bars read %+v", p)
			}
		}},
		{"line", `chart:stacked="true" chart:symbol-type="automatic"`, odfSeries(1, 3, "plot", ""), func(t *testing.T, p chartPlot) {
			if p.kind != "line" || p.grouping != "stacked" || !p.series[0].marker {
				t.Errorf("lines read %+v", p)
			}
		}},
		{"area", ``, odfSeries(1, 3, "", ""), func(t *testing.T, p chartPlot) {
			if p.kind != "area" || p.grouping != "standard" {
				t.Errorf("areas read %+v", p)
			}
		}},
		{"circle", `chart:angle-offset="0"`, odfSeries(1, 3, "", `<chart:data-point chart:style-name="red"/>`), func(t *testing.T, p chartPlot) {
			s := p.series[0]
			if p.kind != "pie" || !p.vary || p.firstAng != 90 || s.points[0] != "#ff0000" || s.points[1] != odfChartPalette[1] || s.points[2] != odfChartPalette[2] {
				t.Errorf("a pie reads %+v, points %v", p, s.points)
			}
		}},
		{"ring", ``, odfSeries(1, 3, "", ""), func(t *testing.T, p chartPlot) {
			if p.kind != "doughnut" || p.hole != 0.5 || p.firstAng != 0 {
				t.Errorf("a ring reads %+v", p)
			}
		}},
		{"scatter", ``, odfSeries(2, 3, "", `<chart:domain table:cell-range-address="`+column(1, 2, 4)+`"/>`), func(t *testing.T, p chartPlot) {
			s := p.series[0]
			if p.kind != "scatter" || !slices.Equal(s.xs, []float64{1, 2, 3}) || !slices.Equal(s.vals, []float64{4, 5, 6}) {
				t.Errorf("a scatter reads %+v", s)
			}
		}},
		{"bubble", ``, odfSeries(3, 3, "", `<chart:domain table:cell-range-address="`+column(2, 2, 4)+`"/><chart:domain table:cell-range-address="`+column(1, 2, 4)+`"/>`),
			func(t *testing.T, p chartPlot) {
				s := p.series[0]
				if p.kind != "bubble" || !slices.Equal(s.xs, []float64{1, 2, 3}) || !slices.Equal(s.vals, []float64{4, 5, 6}) || !slices.Equal(s.sizes, []float64{7, 8, 9}) {
					t.Errorf("a bubble chart reads %+v", s)
				}
			}},
		{"filled-radar", ``, odfSeries(1, 3, "", ""), func(t *testing.T, p chartPlot) {
			if p.kind != "radar" || p.radarStyle != "filled" {
				t.Errorf("a filled radar reads %+v", p)
			}
		}},
		{"stock", ``, odfSeries(1, 3, "", "") + odfSeries(2, 3, "", "") + odfSeries(3, 3, "", "") + odfSeries(4, 3, "", ""), func(t *testing.T, p chartPlot) {
			var names []string
			for _, s := range p.series {
				names = append(names, s.name)
			}
			if p.kind != "stock" || strings.Join(names, ",") != "S1,S3,S2,S4" {
				t.Errorf("open, low, high and close read as %v, want open, high, low, close", names)
			}
		}},
	} {
		s := odfChartSpec{class: tc.class, styles: chartStyle("plot", tc.props, "") + chartStyle("red", "", `draw:fill-color="#ff0000"`), series: tc.series, table: table}
		c, err := readSpec(t, s)
		if err != nil {
			t.Fatalf("%s: %v", tc.class, err)
		}
		if len(c.plots) != 1 {
			t.Fatalf("%s reads %d plots", tc.class, len(c.plots))
		}
		tc.check(t, c.plots[0])
		if !strings.Contains(c.svg(320, 240), "<svg") {
			t.Errorf("%s draws nothing", tc.class)
		}
	}
}

// A chart of a class lys does not draw (one ODF does not define), of no
// class, without its own table, or no chart at all, reads as no chart,
// each for its reason.
func TestAnODFChartItCannotReadSaysWhy(t *testing.T) {
	for name, tc := range map[string]struct {
		spec odfChartSpec
		want error
	}{
		"pyramid":  {odfChartSpec{class: "pyramid", series: odfSeries(1, 4, "", ""), table: barSpec().table}, errODFChartClass},
		"no class": {odfChartSpec{series: odfSeries(1, 4, "", ""), table: barSpec().table}, errODFChartClass},
		"no table": {odfChartSpec{class: "bar", series: odfSeries(1, 4, "", "")}, errODFChartValues},
	} {
		if _, err := readSpec(t, tc.spec); err == nil || !strings.Contains(err.Error(), tc.want.Error()) {
			t.Errorf("%s reads with %v, want %v", name, err, tc.want)
		}
	}
	o := &ooxml{mem: map[string][]byte{"Object 1/content.xml": []byte(`<office:document-content ` + odfChartNS + `><office:body><office:drawing/></office:body></office:document-content>`)}}
	obj, err := parseXML([]byte(`<draw:object ` + odfChartNS + ` xlink:href="./Object 1"/>`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := odfChartSVG(o, obj, 100, 100); err != errODFNoChart {
		t.Errorf("an object of no chart draws with %v, want %v", err, errODFNoChart)
	}
}

// A category axis that hides its labels hides them whether it comes
// before or after the value axis; one that does not shows them.
func TestAnODFCategoryAxisHidesItsLabelsInAnyOrder(t *testing.T) {
	x := `<chart:axis chart:dimension="x" chart:name="primary-x" chart:style-name="xax"/>`
	y := `<chart:axis chart:dimension="y" chart:name="primary-y" chart:style-name="yax"/>`
	for _, c := range []struct {
		name, axes, props string
		want              bool
	}{
		{"x then y", x + y, `chart:display-label="false"`, true},
		{"y then x", y + x, `chart:display-label="false"`, true},
		{"shown", x + y, `chart:display-label="true"`, false},
	} {
		s := barSpec()
		s.axes = c.axes
		s.styles += chartStyle("xax", c.props, "")
		ch, err := readSpec(t, s)
		if err != nil {
			t.Fatal(err)
		}
		if ch.axis.catDeleted != c.want {
			t.Errorf("%s: the category axis hides its labels %v, want %v", c.name, ch.axis.catDeleted, c.want)
		}
	}
}

// A title and subtitle take room for both their lines: the plot's top
// gridline lies under the subtitle, as under a title of one line.
func TestATitleTakesRoomForEachOfItsLines(t *testing.T) {
	baselines := regexp.MustCompile(`<text x="[0-9.]+" y="([0-9.]+)"[^>]*font-size="16"`)
	gridlines := regexp.MustCompile(`<line x1="[0-9.]+" y1="([0-9.]+)" x2="[0-9.]+" y2="[0-9.]+" stroke="#d9d9d9"/>`)
	for _, title := range []string{`<chart:title><text:p>Sales</text:p></chart:title><chart:subtitle><text:p>2026</text:p></chart:subtitle>`, odfTitle("Sales")} {
		s := barSpec()
		s.title = title
		c, err := readSpec(t, s)
		if err != nil {
			t.Fatal(err)
		}
		drawing := c.svg(360, 240)
		last, top := 0.0, math.Inf(1)
		for _, m := range baselines.FindAllStringSubmatch(drawing, -1) {
			v, _ := strconv.ParseFloat(m[1], 64)
			last = math.Max(last, v)
		}
		for _, m := range gridlines.FindAllStringSubmatch(drawing, -1) {
			v, _ := strconv.ParseFloat(m[1], 64)
			top = math.Min(top, v)
		}
		if last == 0 || top < last+4 {
			t.Errorf("%s: the title's last line stands at %g and the plot's top gridline at %g", c.title, last, top)
		}
	}
}

// A surface's bands follow its z axis, of its altitudes: from its
// minimum to its maximum in steps of its major interval; its y axis
// titles its rows, its z axis its altitudes.
func TestAnODFSurfacesBandsFollowItsZAxis(t *testing.T) {
	s := surfaceSpec()
	s.styles += chartStyle("zax", `chart:minimum="0" chart:maximum="12" chart:interval-major="3"`, "")
	s.axes += `<chart:axis chart:dimension="z" chart:name="primary-z" chart:style-name="zax">` + odfTitle("Height") + `</chart:axis>`
	c, err := readSpec(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := surfaceTicks(c.plots[0], c.axis); !ok || !slices.Equal(got, []float64{0, 3, 6, 9, 12}) {
		t.Errorf("the surface bands at %v, want 0 to 12 in threes", got)
	}
	if c.serTitle != "Depth" || c.axis.title != "Height" {
		t.Errorf("the surface's y and z axes read titles %q and %q, want Depth and Height", c.serTitle, c.axis.title)
	}
	if drawing := c.svg(360, 240); !strings.Contains(drawing, ">9-12</text>") {
		t.Error("the legend holds no band from 9 to 12")
	}
}

// odfTitle is an axis's or a chart's title of text.
func odfTitle(text string) string {
	return `<chart:title><text:p>` + text + `</text:p></chart:title>`
}

// titledSpec is barSpec with its category axis titled Quarter and its
// value axis Units.
func titledSpec() odfChartSpec {
	s := barSpec()
	s.axes = `<chart:axis chart:dimension="x" chart:name="primary-x">` + odfTitle("Quarter") + `<chart:categories table:cell-range-address="` + column(0, 2, 5) + `"/></chart:axis>` +
		`<chart:axis chart:dimension="y" chart:name="primary-y" chart:style-name="yax">` + odfTitle("Units") + `<chart:grid chart:class="major"/></chart:axis>`
	return s
}

// An OpenDocument chart's axes read their titles: the x axis's as the
// category axis's, the y axis's as the value axis's, a secondary y
// axis's as its own, the z axis's as the series axis's; an axis with no
// title reads none.
func TestAnODFChartReadsItsAxisTitles(t *testing.T) {
	s := titledSpec()
	s.axes += `<chart:axis chart:dimension="y" chart:name="secondary-y">` + odfTitle("Share") + `</chart:axis>` +
		`<chart:axis chart:dimension="z" chart:name="primary-z">` + odfTitle("Depth") + `</chart:axis>`
	s.series = odfSeries(1, 4, "north", "") + strings.Replace(odfSeries(2, 4, "", ""), "<chart:series ", `<chart:series chart:attached-axis="secondary-y" `, 1)
	c, err := readSpec(t, s)
	if err != nil {
		t.Fatal(err)
	}
	if c.catTitle != "Quarter" || c.axis.title != "Units" || c.secondary == nil || c.secondary.title != "Share" || c.serTitle != "Depth" {
		t.Errorf("the axes read titles %q, %q, %v and %q", c.catTitle, c.axis.title, c.secondary, c.serTitle)
	}
	c, err = readSpec(t, barSpec())
	if err != nil {
		t.Fatal(err)
	}
	if c.catTitle != "" || c.axis.title != "" || c.serTitle != "" {
		t.Errorf("untitled axes read titles %q, %q and %q", c.catTitle, c.axis.title, c.serTitle)
	}
}

// surfaceSpec is a surface of three series over four categories, its
// first band green, its axes titled.
func surfaceSpec() odfChartSpec {
	return odfChartSpec{
		class:  "surface",
		styles: chartStyle("plot", ``, ``) + chartStyle("green", ``, `draw:fill-color="#00aa00"`),
		axes: `<chart:axis chart:dimension="x" chart:name="primary-x">` + odfTitle("Width") + `<chart:categories table:cell-range-address="` + column(0, 2, 5) + `"/></chart:axis>` +
			`<chart:axis chart:dimension="y" chart:name="primary-y">` + odfTitle("Depth") + `</chart:axis>`,
		series: odfSeries(1, 4, "", `<chart:data-point chart:style-name="green"/>`) + odfSeries(2, 4, "", "") + odfSeries(3, 4, "", ""),
		table:  localTable([]string{"1", "2", "3"}, []string{"a", "b", "c", "d"}, []float64{1, 3, 5, 3}, []float64{2, 6, 9, 5}, []float64{1, 4, 6, 2}),
	}
}

// ganttSpec is a Gantt chart of tasks starting at 1, 2, 3 and 4 and
// ending at 3, 1, 5 and 6, starts in green and ends in red.
func ganttSpec() odfChartSpec {
	return odfChartSpec{
		class:  "gantt",
		styles: chartStyle("plot", ``, ``) + chartStyle("green", ``, `draw:fill-color="#00aa00"`) + chartStyle("red", ``, `draw:fill-color="#ff0000"`),
		axes: `<chart:axis chart:dimension="x" chart:name="primary-x"><chart:categories table:cell-range-address="` + column(0, 2, 5) + `"/></chart:axis>` +
			`<chart:axis chart:dimension="y" chart:name="primary-y"><chart:grid chart:class="major"/></chart:axis>`,
		series: odfSeries(1, 4, "green", "") + odfSeries(2, 4, "red", ""),
		table:  localTable([]string{"Start", "End"}, quarters, []float64{1, 2, 3, 4}, []float64{3, 1, 5, 6}),
	}
}

// A surface reads its series as the rows of its grid, from a series a
// row or from one series over a range of rows and columns, and its y
// axis's title as that of the rows; a Gantt chart reads its series as
// starts and ends, its bars across where its plot says so.
func TestODFSurfaceAndGanttReadAsTheirPlots(t *testing.T) {
	c, err := readSpec(t, surfaceSpec())
	if err != nil {
		t.Fatal(err)
	}
	if p := c.plots[0]; len(c.plots) != 1 || p.kind != "surface" || len(p.series) != 3 || !slices.Equal(p.series[1].vals, []float64{2, 6, 9, 5}) || p.series[0].points[0] != "#00aa00" {
		t.Errorf("a surface of a series a row reads %+v", c.plots)
	}
	if c.serTitle != "Depth" || c.catTitle != "Width" {
		t.Errorf("a surface's axes read titles %q and %q, want Depth and Width", c.serTitle, c.catTitle)
	}
	grid := surfaceSpec()
	grid.series = `<chart:series chart:values-cell-range-address="local-table.$B$2:.$D$5"/>`
	c, err = readSpec(t, grid)
	if err != nil {
		t.Fatal(err)
	}
	if p := c.plots[0]; len(p.series) != 4 || !slices.Equal(p.series[0].vals, []float64{1, 2, 1}) || !slices.Equal(p.series[3].vals, []float64{3, 5, 2}) {
		t.Errorf("a surface over a grid reads %+v", p.series)
	}
	g := ganttSpec()
	g.styles = strings.Replace(g.styles, `style:name="plot" style:family="chart"><style:chart-properties `, `style:name="plot" style:family="chart"><style:chart-properties chart:vertical="true" `, 1)
	c, err = readSpec(t, g)
	if err != nil {
		t.Fatal(err)
	}
	if p := c.plots[0]; len(c.plots) != 1 || p.kind != "gantt" || !p.horiz || len(p.series) != 2 || !slices.Equal(p.series[1].vals, []float64{3, 1, 5, 6}) {
		t.Errorf("a Gantt chart reads %+v", c.plots)
	}
}

// A Gantt chart draws a bar for each task from its start to its end, in
// its starts' colour where it ends after it starts and its ends' where
// it ends before; a series left without its pair draws nothing.
func TestAGanttChartDrawsFromStartToEnd(t *testing.T) {
	c, err := readSpec(t, ganttSpec())
	if err != nil {
		t.Fatal(err)
	}
	drawing := c.svg(320, 240)
	starts, ends := barHeights(drawing, "#00aa00"), barHeights(drawing, "#ff0000")
	if len(starts) != 3 || len(ends) != 1 {
		t.Fatalf("the chart draws %v in the starts' colour and %v in the ends', want three and one", starts, ends)
	}
	unit := ends[0]
	for i, want := range []float64{2, 2, 2} {
		if math.Abs(starts[i]-want*unit) > 0.02 {
			t.Errorf("task %d is %g high, want %g", i, starts[i], want*unit)
		}
	}
	single := ganttSpec()
	single.series = odfSeries(1, 4, "green", "")
	if c, err = readSpec(t, single); err != nil {
		t.Fatal(err)
	}
	if bars := barHeights(c.svg(320, 240), "#00aa00"); len(bars) != 0 {
		t.Errorf("a lone start series draws %v", bars)
	}
}

// OpenDocument charts draw as their goldens: columns with their value
// axis titled on the left and their category axis below, a surface seen
// from above in bands of LibreOffice's colours (the first in its first
// point's), and a Gantt chart's tasks.
func TestODFChartsDrawAsTheirGoldens(t *testing.T) {
	for _, g := range []struct {
		name string
		spec odfChartSpec
	}{{"odfchart-axis-titles", titledSpec()}, {"odfchart-surface", surfaceSpec()}, {"odfchart-gantt", ganttSpec()}} {
		c, err := readSpec(t, g.spec)
		if err != nil {
			t.Fatal(err)
		}
		checkChartGolden(t, g.name, c.svg(360, 240))
	}
}

// barHeights are the heights of the bars an SVG drawing paints in col,
// left to right, but for its legend's swatch.
func barHeights(svg, col string) []float64 {
	re := regexp.MustCompile(`<rect x="[0-9.]+" y="[0-9.]+" width="([0-9.]+)" height="([0-9.]+)" fill="` + col + `"`)
	var out []float64
	for _, m := range re.FindAllStringSubmatch(svg, -1) {
		if m[1] == "8" && m[2] == "8" {
			continue
		}
		h, _ := strconv.ParseFloat(m[2], 64)
		out = append(out, h)
	}
	return out
}

// odsWithChart is a spreadsheet of a sheet whose cell B2 holds a frame
// 4 by 3 inches of the chart object content, and of replacement, a
// picture, where it is not "".
func odsWithChart(t *testing.T, content, replacement string) []byte {
	t.Helper()
	rep := ""
	files := map[string]string{
		"mimetype":             "application/vnd.oasis.opendocument.spreadsheet",
		"Object 1/content.xml": content,
	}
	if replacement != "" {
		rep = `<draw:image xlink:href="./ObjectReplacements/Object 1"/>`
		files["ObjectReplacements/Object 1"] = replacement
	}
	files["content.xml"] = `<office:document-content ` + odfChartNS + `><office:body><office:spreadsheet><table:table table:name="Sheet1">` +
		`<table:table-row><table:table-cell office:value-type="string"><text:p>Above</text:p></table:table-cell></table:table-row>` +
		`<table:table-row><table:table-cell/><table:table-cell><draw:frame draw:name="Chart" svg:x="0in" svg:y="0in" svg:width="4in" svg:height="3in">` +
		`<draw:object xlink:href="./Object 1"/>` + rep + `</draw:frame></table:table-cell></table:table-row>` +
		`</table:table></office:spreadsheet></office:body></office:document-content>`
	return zipOf(t, files)
}

// A spreadsheet's bar chart draws over its sheet where its cell holds
// it, at its frame's size, its bars as tall as its own table's values
// say.
func TestAnODSBarChartDrawsItsBarsFromItsCache(t *testing.T) {
	d, err := Load(odsWithChart(t, barSpec().content(), ""))
	if err != nil {
		t.Fatal(err)
	}
	page, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<div class="drawing" style="left:(\d+)px;top:(\d+)px;width:384px;height:288px"><img src="(xl/media/[^"]+\.svg)"`).FindStringSubmatch(string(page))
	if m == nil {
		t.Fatalf("the sheet places no chart:\n%s", page)
	}
	if left, _ := strconv.Atoi(m[1]); left == 0 {
		t.Errorf("the chart cell B2 holds lies at the sheet's left edge")
	}
	svg, err := d.Read(m[3])
	if err != nil {
		t.Fatal(err)
	}
	h := barHeights(string(svg), "#00aa00")
	if len(h) != 4 {
		t.Fatalf("the chart draws %d green bars, want North's four:\n%s", len(h), svg)
	}
	for i, v := range h {
		if math.Abs(v/h[0]-float64(i+1)) > 0.02 {
			t.Errorf("bar %d is %g tall, %g times the first, want %d times", i+1, v, v/h[0], i+1)
		}
	}
	if south := barHeights(string(svg), odfChartPalette[1]); len(south) != 3 {
		t.Errorf("South draws %d bars, want three, none for its empty cell", len(south))
	}
	if !strings.Contains(string(svg), ">Sales</text>") || !strings.Contains(string(svg), ">2026</text>") {
		t.Error("the chart draws no title and subtitle")
	}
	if n := greenPixels(t, d); n < 2000 {
		t.Errorf("the sheet draws %d green pixels, want the chart's bars", n)
	}
}

// A chart the reader cannot draw (of an unknown class, or without its
// own table) shows its frame's replacement picture; with none, nothing.
func TestAnODFChartItCannotDrawShowsItsReplacement(t *testing.T) {
	pyramid := barSpec()
	pyramid.class = "pyramid"
	lost := barSpec()
	lost.table = ""
	png := pngOf(t, 8, 8, color.NRGBA{R: 255, A: 255})
	for name, spec := range map[string]odfChartSpec{"pyramid": pyramid, "no table": lost} {
		d, err := Load(odsWithChart(t, spec.content(), png))
		if err != nil {
			t.Fatal(err)
		}
		page, err := d.Read("sheet1.xhtml")
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`<img src="(xl/media/[^"]+)"`).FindStringSubmatch(string(page))
		if m == nil || strings.HasSuffix(m[1], ".svg") {
			t.Fatalf("%s: the sheet shows %v, want the replacement picture:\n%s", name, m, page)
		}
		if b, err := d.Read(m[1]); err != nil || string(b) != png {
			t.Errorf("%s: the picture shown is %d bytes, %v; want the replacement's", name, len(b), err)
		}
		d, err = Load(odsWithChart(t, spec.content(), ""))
		if err != nil {
			t.Fatal(err)
		}
		if page, _ := d.Read("sheet1.xhtml"); strings.Contains(string(page), `class="drawing"`) {
			t.Errorf("%s without a replacement shows a drawing:\n%s", name, page)
		}
	}
}

// A text's and a presentation's chart objects draw where their frames
// put them, packaged or inline in a flat file.
func TestODFTextsAndPresentationsDrawTheirCharts(t *testing.T) {
	frame := `<draw:frame draw:name="Chart" svg:x="1in" svg:y="1in" svg:width="4in" svg:height="3in"><draw:object xlink:href="./Object 1"/></draw:frame>`
	text := zipOf(t, map[string]string{
		"mimetype": "application/vnd.oasis.opendocument.text",
		"content.xml": `<office:document-content ` + odfChartNS + `><office:body><office:text><text:p>Before</text:p><text:p>` + frame +
			`</text:p></office:text></office:body></office:document-content>`,
		"Object 1/content.xml": barSpec().content(),
	})
	slides := zipOf(t, map[string]string{
		"mimetype": "application/vnd.oasis.opendocument.presentation",
		"content.xml": `<office:document-content ` + odfChartNS + ` xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"><office:body><office:presentation>` +
			`<draw:page draw:name="One">` + frame + `</draw:page></office:presentation></office:body></office:document-content>`,
		"Object 1/content.xml": barSpec().content(),
	})
	flat := []byte(`<?xml version="1.0" encoding="UTF-8"?><office:document ` + odfChartNS + ` office:mimetype="application/vnd.oasis.opendocument.text"><office:body><office:text><text:p>` +
		`<draw:frame draw:name="Chart" svg:width="4in" svg:height="3in"><draw:object><office:document office:mimetype="application/vnd.oasis.opendocument.chart">` +
		`<office:automatic-styles>` + barSpec().styles + `</office:automatic-styles><office:body><office:chart>` + barSpec().element() +
		`</office:chart></office:body></office:document></draw:object></draw:frame></text:p></office:text></office:body></office:document>`)
	for name, data := range map[string][]byte{"odt": text, "odp": slides, "fodt": flat} {
		d, err := Load(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if n := greenPixels(t, d); n < 2000 {
			t.Errorf("%s draws %d green pixels, want its chart's bars", name, n)
		}
	}
}

// A malformed chart object reads what it can, never fails, and never
// draws a coordinate that is no number.
func FuzzODFChart(f *testing.F) {
	f.Add([]byte(barSpec().content()))
	f.Add([]byte(odfChartSpec{class: "bubble", series: odfSeries(3, 3, "", `<chart:domain table:cell-range-address="local-table.C2:.C4"/>`),
		table: localTable([]string{"a", "b", "c"}, []string{"x", "y", "z"}, []float64{1, 2, 3}, []float64{4, 5, 6}, []float64{7, 8, 9})}.content()))
	for _, s := range []odfChartSpec{titledSpec(), surfaceSpec(), ganttSpec()} {
		f.Add([]byte(s.content()))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		root, err := parseMixed(data)
		if err != nil {
			return
		}
		c, err := readODFChart(root.child("body").child("chart").child("chart"), readODFStyles(root))
		if err != nil {
			return
		}
		if bad := nonFiniteAttr(c.svg(200, 120)); bad != "" {
			t.Errorf("the chart draws %s", bad)
		}
	})
}

// A chart whose axis bounds or values are past what it draws (NaN, an
// infinity, a number past chartMaxValue) draws without them, never
// failing: an OpenDocument chart and a DrawingML one alike.
func TestAChartOfValuesPastDrawingDrawsWithoutThem(t *testing.T) {
	for _, bad := range []string{"NaN", "Inf", "-Inf", "1e308"} {
		s := barSpec()
		s.styles = strings.Replace(s.styles, `chart:minimum="0" chart:maximum="5"`, `chart:minimum="-1e308" chart:maximum="`+bad+`"`, 1)
		s.table = strings.Replace(s.table, `office:value="4"`, `office:value="`+bad+`"`, 1)
		c, err := readSpec(t, s)
		if err != nil {
			t.Fatal(err)
		}
		if c.axis.max != nil || c.axis.min != nil {
			t.Errorf("an axis bound %s reads %v to %v, want neither", bad, c.axis.min, c.axis.max)
		}
		if v := c.plots[0].series[1].vals[0]; !math.IsNaN(v) {
			t.Errorf("a value %s reads %g, want none", bad, v)
		}
		if svg := c.svg(320, 240); !strings.Contains(svg, "</svg>") || strings.Contains(svg, "NaN") || strings.Contains(svg, "Inf") {
			t.Errorf("a chart of %s draws %.200s", bad, svg)
		}
		root, err := parseXML([]byte(chartPart("", columnChart+series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+
			`</c:barChart><c:catAx/><c:valAx><c:scaling><c:min val="`+bad+`"/></c:scaling></c:valAx>`, "")))
		if err != nil {
			t.Fatal(err)
		}
		if svg := chartSVG(root, ooxmlTheme{}, 320, 240); strings.Contains(svg, "NaN") || strings.Contains(svg, "Inf") {
			t.Errorf("a DrawingML axis from %s draws %.200s", bad, svg)
		}
	}
	for _, r := range [][2]float64{{math.NaN(), 5}, {math.Inf(-1), math.Inf(1)}, {-1e308, 1e308}} {
		ticks := niceTicks(r[0], r[1])
		if len(ticks) == 0 || slices.ContainsFunc(ticks, func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }) {
			t.Errorf("the ticks from %g to %g are %v", r[0], r[1], ticks)
		}
	}
}
