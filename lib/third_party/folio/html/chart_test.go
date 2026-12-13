package html

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/svg"
)

const chartNS = `xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`

// series is a chart series named name over cats with vals, its fill
// spPr if any.
func series(i int, name string, cats []string, vals []float64, spPr string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<c:ser><c:idx val="%d"/><c:order val="%d"/><c:tx><c:strRef><c:strCache><c:ptCount val="1"/><c:pt idx="0"><c:v>%s</c:v></c:pt></c:strCache></c:strRef></c:tx>%s`, i, i, name, spPr)
	fmt.Fprintf(&b, `<c:cat><c:strRef><c:strCache><c:ptCount val="%d"/>`, len(cats))
	for k, cat := range cats {
		fmt.Fprintf(&b, `<c:pt idx="%d"><c:v>%s</c:v></c:pt>`, k, cat)
	}
	fmt.Fprintf(&b, `</c:strCache></c:strRef></c:cat><c:val><c:numRef><c:numCache><c:formatCode>General</c:formatCode><c:ptCount val="%d"/>`, len(vals))
	for k, v := range vals {
		if !math.IsNaN(v) {
			fmt.Fprintf(&b, `<c:pt idx="%d"><c:v>%g</c:v></c:pt>`, k, v)
		}
	}
	b.WriteString(`</c:numCache></c:numRef></c:val></c:ser>`)
	return b.String()
}

// chartPart is a chart part of a title, a plot area and a legend.
func chartPart(title, plots, legend string) string {
	t := ""
	if title != "" {
		t = `<c:title><c:tx><c:rich><a:p><a:r><a:t>` + title + `</a:t></a:r></a:p></c:rich></c:tx></c:title>`
	}
	l := ""
	if legend != "" {
		l = `<c:legend><c:legendPos val="` + legend + `"/></c:legend>`
	}
	return `<c:chartSpace ` + chartNS + `><c:chart>` + t + `<c:plotArea>` + plots + `</c:plotArea>` + l + `</c:chart></c:chartSpace>`
}

var quarters = []string{"Q1", "Q2", "Q3", "Q4"}

// numCache is a number cache of vals.
func numCache(vals []float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<c:numRef><c:numCache><c:ptCount val="%d"/>`, len(vals))
	for k, v := range vals {
		fmt.Fprintf(&b, `<c:pt idx="%d"><c:v>%g</c:v></c:pt>`, k, v)
	}
	b.WriteString(`</c:numCache></c:numRef>`)
	return b.String()
}

// xySeries is a scatter or bubble series of points at xs and ys, sized
// by sizes for a bubble series, its shape properties spPr.
func xySeries(i int, name string, xs, ys, sizes []float64, spPr string) string {
	out := fmt.Sprintf(`<c:ser><c:idx val="%d"/><c:order val="%d"/><c:tx><c:v>%s</c:v></c:tx>%s<c:xVal>%s</c:xVal><c:yVal>%s</c:yVal>`, i, i, name, spPr, numCache(xs), numCache(ys))
	if sizes != nil {
		out += `<c:bubbleSize>` + numCache(sizes) + `</c:bubbleSize>`
	}
	return out + `</c:ser>`
}

// The charts the goldens hold, one per kind.
var goldenCharts = map[string]string{
	"chart-column": chartPart("Sales", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		series(0, "North", quarters, []float64{4, 6, 3, 8}, "")+series(1, "South", quarters, []float64{2, 5, 7, 6}, `<c:spPr><a:solidFill><a:schemeClr val="accent6"><a:lumMod val="75000"/></a:schemeClr></a:solidFill></c:spPr>`)+
		`</c:barChart><c:catAx/><c:valAx><c:majorGridlines/><c:numFmt formatCode="0.0" sourceLinked="0"/></c:valAx>`, "b"),
	"chart-bar-stacked": chartPart("", `<c:barChart><c:barDir val="bar"/><c:grouping val="stacked"/>`+
		series(0, "A", quarters, []float64{1, 2, 3, 4}, "")+series(1, "B", quarters, []float64{4, 3, 2, 1}, "")+
		`</c:barChart><c:catAx/><c:valAx><c:majorGridlines/></c:valAx>`, "r"),
	"chart-line": chartPart("Trend", `<c:lineChart><c:grouping val="standard"/>`+
		series(0, "Up", quarters, []float64{1, 3, math.NaN(), 7}, "")+series(1, "Flat", quarters, []float64{4, 4, 4, 4}, "")+
		`<c:marker val="1"/></c:lineChart><c:catAx/><c:valAx><c:majorGridlines/></c:valAx>`, "t"),
	"chart-area-percent": chartPart("", `<c:areaChart><c:grouping val="percentStacked"/>`+
		series(0, "X", quarters, []float64{1, 1, 3, 2}, "")+series(1, "Y", quarters, []float64{3, 1, 1, 2}, "")+
		`</c:areaChart><c:catAx/><c:valAx><c:numFmt formatCode="0%" sourceLinked="0"/><c:crossBetween val="midCat"/></c:valAx>`, "r"),
	"chart-pie": chartPart("Share", `<c:pieChart><c:varyColors val="1"/>`+
		series(0, "Share", []string{"Red", "Green", "Blue"}, []float64{50, 30, 20}, "")+
		`<c:dLbls><c:showPercent val="1"/></c:dLbls></c:pieChart>`, "r"),
	"chart-scatter": chartPart("Fit", `<c:scatterChart><c:scatterStyle val="lineMarker"/>`+
		xySeries(0, "Points", []float64{1, 2, 3.5, 5, 6}, []float64{2, 3.8, 4.1, 7, 9.5}, nil, `<c:spPr><a:ln><a:noFill/></a:ln></c:spPr>`)+
		xySeries(1, "Line", []float64{0, 6}, []float64{1, 9}, nil, "")+`</c:scatterChart><c:valAx><c:majorGridlines/></c:valAx><c:valAx/>`, "b"),
	"chart-bubble": chartPart("", `<c:bubbleChart>`+
		xySeries(0, "Cities", []float64{1, 3, 5}, []float64{2, 6, 3}, []float64{10, 40, 90}, "")+`</c:bubbleChart><c:valAx><c:majorGridlines/></c:valAx><c:valAx/>`, ""),
	"chart-radar": chartPart("", `<c:radarChart><c:radarStyle val="marker"/>`+
		series(0, "Me", []string{"Speed", "Power", "Range", "Cost", "Ease"}, []float64{4, 3, 5, 2, 4}, "")+
		series(1, "You", []string{"Speed", "Power", "Range", "Cost", "Ease"}, []float64{2, 5, 3, 4, 3}, "")+`<c:marker val="1"/></c:radarChart>`, "r"),
	"chart-combo": chartPart("Revenue and margin", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		series(0, "Revenue", quarters, []float64{120, 150, 90, 180}, "")+`<c:axId val="1"/><c:axId val="2"/></c:barChart>`+
		`<c:lineChart><c:grouping val="standard"/>`+series(1, "Margin", quarters, []float64{0.12, 0.18, 0.08, 0.22}, "")+
		`<c:marker val="1"/><c:axId val="3"/><c:axId val="4"/></c:lineChart>`+
		`<c:catAx><c:axId val="1"/><c:axPos val="b"/></c:catAx><c:valAx><c:axId val="2"/><c:axPos val="l"/><c:majorGridlines/></c:valAx>`+
		`<c:catAx><c:axId val="3"/><c:delete val="1"/><c:axPos val="b"/></c:catAx><c:valAx><c:axId val="4"/><c:axPos val="r"/><c:numFmt formatCode="0%" sourceLinked="0"/></c:valAx>`, "b"),
	"chart-stock": chartPart("", `<c:stockChart>`+
		series(0, "Open", quarters, []float64{20, 24, 22, 26}, "")+series(1, "High", quarters, []float64{25, 27, 26, 30}, "")+
		series(2, "Low", quarters, []float64{18, 21, 19, 24}, "")+series(3, "Close", quarters, []float64{24, 22, 25, 29}, "")+
		`<c:hiLowLines/><c:upDownBars><c:upBars/><c:downBars/></c:upDownBars></c:stockChart><c:catAx/><c:valAx><c:majorGridlines/></c:valAx>`, ""),
	"chart-bar-of-pie": chartPart("", `<c:ofPieChart><c:ofPieType val="bar"/><c:varyColors val="1"/>`+
		series(0, "Spend", []string{"Rent", "Food", "Travel", "Books", "Music"}, []float64{40, 30, 15, 10, 5}, "")+
		`<c:splitType val="pos"/><c:splitPos val="3"/><c:secondPieSize val="75"/></c:ofPieChart>`, "b"),
	"chart-pie-of-pie": chartPart("", `<c:ofPieChart><c:ofPieType val="pie"/><c:varyColors val="1"/>`+
		series(0, "Spend", []string{"Rent", "Food", "Travel", "Books", "Music"}, []float64{40, 30, 15, 10, 5}, "")+
		`<c:splitType val="val"/><c:splitPos val="20"/></c:ofPieChart>`, ""),
	"chart-surface": chartPart("", `<c:surfaceChart>`+
		series(0, "1", []string{"a", "b", "c", "d"}, []float64{1, 3, 5, 3}, "")+series(1, "2", []string{"a", "b", "c", "d"}, []float64{2, 6, 9, 5}, "")+
		series(2, "3", []string{"a", "b", "c", "d"}, []float64{1, 4, 6, 2}, "")+`</c:surfaceChart>`, "r"),
	"chart-trend": chartPart("", `<c:scatterChart><c:scatterStyle val="lineMarker"/>`+
		strings.Replace(xySeries(0, "Data", []float64{1, 2, 3, 4, 5, 6}, []float64{1.2, 3.9, 9.1, 15.8, 25.3, 35.9}, nil, `<c:spPr><a:ln><a:noFill/></a:ln></c:spPr>`),
			"<c:xVal>", `<c:trendline><c:trendlineType val="linear"/><c:forward val="1"/></c:trendline><c:trendline><c:spPr><a:ln><a:solidFill><a:srgbClr val="C00000"/></a:solidFill></a:ln></c:spPr><c:trendlineType val="poly"/><c:order val="2"/></c:trendline><c:xVal>`, 1)+
		`</c:scatterChart><c:valAx><c:majorGridlines/></c:valAx><c:valAx/>`, ""),
	"chart-log": chartPart("", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		series(0, "Size", []string{"a", "b", "c", "d"}, []float64{3, 40, 700, 9000}, "")+
		`</c:barChart><c:catAx/><c:valAx><c:scaling><c:logBase val="10"/></c:scaling><c:majorGridlines/><c:numFmt formatCode="#,##0" sourceLinked="0"/></c:valAx>`, ""),
	"chart-date": chartPart("", `<c:lineChart><c:grouping val="standard"/>`+
		strings.Replace(series(0, "Visits", []string{"45292", "45323", "45352", "45383"}, []float64{10, 14, 12, 18}, ""),
			"</c:ser>", `<c:trendline><c:trendlineType val="movingAvg"/><c:period val="2"/></c:trendline></c:ser>`, 1)+
		`<c:marker val="1"/></c:lineChart><c:dateAx><c:numFmt formatCode="mmm yy" sourceLinked="0"/></c:dateAx><c:valAx><c:majorGridlines/></c:valAx>`, ""),
	"chart-errors": chartPart("", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		strings.Replace(series(0, "Mean", quarters, []float64{4, 6, 3, 8}, ""), "</c:ser>",
			`<c:errBars><c:errDir val="y"/><c:errBarType val="both"/><c:errValType val="percentage"/><c:val val="25"/></c:errBars></c:ser>`, 1)+
		`</c:barChart><c:lineChart><c:grouping val="standard"/>`+
		strings.Replace(series(1, "Forecast", quarters, []float64{2, 3, 5, 6}, ""), "</c:ser>",
			`<c:trendline><c:trendlineType val="linear"/><c:forward val="2"/></c:trendline>`+
				`<c:errBars><c:errBarType val="plus"/><c:errValType val="cust"/><c:plus><c:numLit><c:ptCount val="4"/><c:pt idx="0"><c:v>1</c:v></c:pt><c:pt idx="2"><c:v>2</c:v></c:pt></c:numLit></c:plus></c:errBars></c:ser>`, 1)+
		`<c:marker val="1"/></c:lineChart><c:catAx/><c:valAx><c:majorGridlines/></c:valAx>`, "b"),
	"chart-scatter-errors": chartPart("", `<c:scatterChart><c:scatterStyle val="lineMarker"/>`+
		strings.Replace(xySeries(0, "Runs", []float64{1, 2, 3, 4}, []float64{2, 4, 3, 5}, nil, `<c:spPr><a:ln><a:noFill/></a:ln></c:spPr>`), "</c:ser>",
			`<c:errBars><c:errDir val="x"/><c:errValType val="fixedVal"/><c:val val="0.3"/><c:noEndCap val="1"/></c:errBars>`+
				`<c:errBars><c:errDir val="y"/><c:errValType val="stdErr"/></c:errBars></c:ser>`, 1)+
		`</c:scatterChart><c:valAx><c:majorGridlines/></c:valAx><c:valAx/>`, ""),
	"chart-doughnut": chartPart("", `<c:doughnutChart><c:varyColors val="1"/>`+
		series(0, "Share", []string{"One", "Two"}, []float64{3, 1}, "")+`<c:holeSize val="60"/></c:doughnutChart>`, "b"),
	"chart-radar-titled": chartPart("", `<c:radarChart><c:radarStyle val="marker"/>`+
		series(0, "Me", []string{"Speed", "Power", "Range", "Cost", "Ease"}, []float64{4, 3, 5, 2, 4}, "")+`<c:marker val="1"/></c:radarChart>`+
		`<c:catAx/><c:valAx>`+axisTitle("Score")+`</c:valAx>`, "r"),
	"chart-axis-titles": chartPart("", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
		series(0, "Revenue", quarters, []float64{120, 150, 90, 180}, "")+`<c:axId val="1"/><c:axId val="2"/></c:barChart>`+
		`<c:lineChart><c:grouping val="standard"/>`+series(1, "Margin", quarters, []float64{0.12, 0.18, 0.08, 0.22}, "")+
		`<c:marker val="1"/><c:axId val="3"/><c:axId val="4"/></c:lineChart>`+
		`<c:catAx><c:axId val="1"/><c:axPos val="b"/>`+axisTitle("Quarter")+`</c:catAx><c:valAx><c:axId val="2"/><c:axPos val="l"/>`+axisTitle("Revenue (k)")+`<c:majorGridlines/></c:valAx>`+
		`<c:catAx><c:axId val="3"/><c:delete val="1"/><c:axPos val="b"/></c:catAx><c:valAx><c:axId val="4"/><c:axPos val="r"/>`+axisTitle("Margin")+`<c:numFmt formatCode="0%" sourceLinked="0"/></c:valAx>`, ""),
}

// axisTitle is an axis's title of text.
func axisTitle(text string) string {
	return `<c:title><c:tx><c:rich><a:p><a:r><a:t>` + text + `</a:t></a:r></a:p></c:rich></c:tx></c:title>`
}

// checkChartGolden rasterises a chart's SVG drawing and compares it with
// the golden of name.
func checkChartGolden(t *testing.T, name, drawing string) {
	t.Helper()
	doc, err := svg.Load([]byte(drawing))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	p, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	golden.Check(t, "testdata", name, out, golden.Tolerance{})
}

// Each kind of chart draws from its cached values as its golden: bars
// side by side and stacked (the first category at the bottom), lines
// with markers broken at a gap, areas stacked to a hundred percent edge
// to edge, a pie with percentages and a doughnut, scattered points with
// and without a line, bubbles sized by area, a radar with markers and
// columns with a line on a secondary axis, a stock chart's high-low
// lines and up and down bars, a bar of pie and a pie of pie split by
// position and by value, a surface seen from above, linear and
// polynomial trendlines (the axes widened for their reach), a
// logarithmic axis and a date axis with a moving average, error bars by
// percentage, custom amounts, fixed values and standard errors, and
// titled category, value and secondary axes, a radar with its value
// axis titled, with their titles, axes,
// gridlines and legends.
func TestChartsDrawAsTheirGoldens(t *testing.T) {
	theme := ooxmlTheme{colors: map[string]string{}}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range goldenCharts {
			if !yield(k) {
				return
			}
		}
	}) {
		root, err := parseXML([]byte(goldenCharts[name]))
		if err != nil {
			t.Fatal(err)
		}
		checkChartGolden(t, name, chartSVG(root, theme, 360, 240))
	}
}

// An axis's title is read from its axis and drawn by the side of the
// plot it stands on: a column chart's value axis on the left and its
// category axis below, a bar chart's the other way round, a secondary
// axis's on the far side, and a scatter's y and x axes on the left and
// below, whichever order they come in, and a radar's value axis on the
// left; an axis with no title draws none.
func TestAxisTitlesStandBesideTheirAxes(t *testing.T) {
	titled := func(pos, title string) string {
		return `<c:valAx><c:axPos val="` + pos + `"/>` + title + `</c:valAx>`
	}
	for _, c := range []struct {
		name, part  string
		left, below string
		far         string
	}{
		{"columns", chartPart("", columnChart+series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+`</c:barChart><c:catAx>`+axisTitle("Cat")+`</c:catAx>`+titled("l", axisTitle("Val")), ""), "Val", "Cat", ""},
		{"bars", chartPart("", `<c:barChart><c:barDir val="bar"/>`+series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+`</c:barChart><c:catAx>`+axisTitle("Cat")+`</c:catAx>`+titled("b", axisTitle("Val")), ""), "Cat", "Val", ""},
		{"secondary", goldenCharts["chart-axis-titles"], "Revenue (k)", "Quarter", "Margin"},
		{"scatter", chartPart("", `<c:scatterChart>`+xySeries(0, "S", []float64{1, 2}, []float64{3, 4}, nil, "")+`</c:scatterChart>`+titled("b", axisTitle("X"))+titled("l", axisTitle("Y")), ""), "Y", "X", ""},
		{"radar", goldenCharts["chart-radar-titled"], "Score", "", ""},
		{"untitled", chartPart("", columnChart+series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+`</c:barChart><c:catAx/><c:valAx/>`, ""), "", "", ""},
	} {
		root, err := parseXML([]byte(c.part))
		if err != nil {
			t.Fatal(err)
		}
		drawing := chartSVG(root, ooxmlTheme{}, 360, 240)
		turned := regexp.MustCompile(`transform="rotate\(-90 [^"]*"[^>]*>([^<]*)<`).FindAllStringSubmatch(drawing, -1)
		var got []string
		for _, m := range turned {
			got = append(got, m[1])
		}
		want := slices.DeleteFunc([]string{c.left, c.far}, func(s string) bool { return s == "" })
		if !slices.Equal(got, want) {
			t.Errorf("%s: the titles turned upright are %q, want %q", c.name, got, want)
		}
		if c.below != "" && !strings.Contains(drawing, `fill="#595959">`+esc(c.below)+`</text>`) {
			t.Errorf("%s: no title %q below the plot", c.name, c.below)
		}
		if c.left == "" && strings.Contains(drawing, "rotate") {
			t.Errorf("%s: an untitled chart draws a title", c.name)
		}
	}
}

// A chart reads its title, its series' names, categories, cached values
// and colours (their own, else the theme's accents), and its legend.
func TestAChartReadsItsCache(t *testing.T) {
	root, err := parseXML([]byte(goldenCharts["chart-column"]))
	if err != nil {
		t.Fatal(err)
	}
	c := readChart(root, ooxmlTheme{colors: map[string]string{"accent1": "#112233", "accent6": "#70ad47"}})
	if c.title != "Sales" || c.legend != "b" || len(c.plots) != 1 || len(c.plots[0].series) != 2 {
		t.Fatalf("the chart reads %+v", c)
	}
	s := c.plots[0].series
	if s[0].name != "North" || !slices.Equal(s[0].cats, quarters) || !slices.Equal(s[0].vals, []float64{4, 6, 3, 8}) || s[0].color != "#112233" {
		t.Errorf("the first series reads %+v", s[0])
	}
	if s[1].color != "#548235" {
		t.Errorf("accent 6 at 75%% lightness is %s, want Office's #548235", s[1].color)
	}
	if c.axis.format != "0.0" || !c.axis.gridlines {
		t.Errorf("the value axis reads %+v", c.axis)
	}
	if !strings.Contains(chartSVG(root, c.theme, 300, 200), ">Sales</text>") {
		t.Error("the drawing holds no title")
	}
}

// The value axis runs in steps of one, two or five times a power of
// ten from at or below the least value to at or above the most.
func TestValueAxisTicksAreRound(t *testing.T) {
	for _, c := range []struct {
		lo, hi float64
		want   []float64
	}{
		{0, 8, []float64{0, 2, 4, 6, 8}},
		{0, 9.5, []float64{0, 2, 4, 6, 8, 10}},
		{-3, 7, []float64{-4, -2, 0, 2, 4, 6, 8}},
		{0, 0.37, []float64{0, 0.1, 0.2, 0.3, 0.4}},
		{5, 5, []float64{5, 5.2, 5.4, 5.6, 5.8, 6}},
	} {
		if got := niceTicks(c.lo, c.hi); !slices.EqualFunc(got, c.want, func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }) {
			t.Errorf("ticks from %g to %g are %v, want %v", c.lo, c.hi, got, c.want)
		}
	}
}

// nonFiniteAttr is the first attribute of an SVG drawing that writes
// NaN or an infinity, "" for none.
func nonFiniteAttr(svg string) string {
	return nonFiniteAttrRE.FindString(svg)
}

var nonFiniteAttrRE = regexp.MustCompile(`[\w-]+="[^"]*(?:NaN|Inf)[^"]*"`)

// chartNumbersPastDrawing are numbers a chart part may write that no
// chart draws: NaN, the infinities, and one past chartMaxValue.
var chartNumbersPastDrawing = []string{"NaN", "Inf", "-Inf", "1e309", "-1e301"}

// A malformed chart draws what it can, never fails, and never writes a
// coordinate that is no number.
func FuzzChart(f *testing.F) {
	for _, c := range goldenCharts {
		f.Add([]byte(c))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		root, err := parseXML(data)
		if err != nil {
			return
		}
		if bad := nonFiniteAttr(chartSVG(root, ooxmlTheme{colors: map[string]string{}}, 200, 120)); bad != "" {
			t.Errorf("the chart draws %s", bad)
		}
	})
}

// A trendline's reach, an error bar's value, a doughnut's hole, a pie's
// first angle and a pie of pie's split position that are no number a
// chart draws, or out of their range, read as none: no reach, no error,
// the default hole, angle and split; and the chart draws no coordinate
// that is no number. An error bar's value may be below 0, reaching as
// far as its magnitude.
func TestAChartReadsNoNumberPastDrawingOrRange(t *testing.T) {
	for _, bad := range append(slices.Clone(chartNumbersPastDrawing), "-3") {
		line := chartPart("", `<c:lineChart><c:grouping val="standard"/>`+strings.Replace(series(0, "S", quarters, []float64{1, 2, 3, 4}, ""), "</c:ser>",
			`<c:trendline><c:trendlineType val="linear"/><c:forward val="`+bad+`"/><c:backward val="`+bad+`"/></c:trendline>`+
				`<c:errBars><c:errValType val="fixedVal"/><c:val val="`+bad+`"/></c:errBars></c:ser>`, 1)+
			`</c:lineChart><c:catAx/><c:valAx/>`, "")
		pies := chartPart("", `<c:doughnutChart>`+series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+
			`<c:firstSliceAng val="`+bad+`"/><c:holeSize val="`+bad+`"/></c:doughnutChart><c:ofPieChart><c:ofPieType val="pie"/>`+
			series(1, "T", []string{"a", "b", "c", "d", "e"}, []float64{5, 4, 3, 2, 1}, "")+`<c:splitType val="pos"/><c:splitPos val="`+bad+`"/></c:ofPieChart>`, "")
		for _, part := range []string{line, pies} {
			root, err := parseXML([]byte(part))
			if err != nil {
				t.Fatal(err)
			}
			c := readChart(root, ooxmlTheme{})
			p := c.plots[0]
			switch p.kind {
			case "line":
				s := p.series[0]
				if tr := s.trends[0]; tr.forward != 0 || tr.backward != 0 {
					t.Errorf("a trendline reaching %s reads %g forward and %g back, want neither", bad, tr.forward, tr.backward)
				}
				if e := s.errors[0]; e.val != 0 && bad != "-3" {
					t.Errorf("an error bar of %s reads %g, want none", bad, e.val)
				}
			case "doughnut":
				if p.hole != 0.5 || p.firstAng != 0 {
					t.Errorf("a doughnut of hole and angle %s reads hole %g and angle %g, want 0.5 and 0", bad, p.hole, p.firstAng)
				}
				var split []int
				for i, on := range splitPoints(c.plots[1].n, c.plots[1].series[0].vals) {
					if on {
						split = append(split, i)
					}
				}
				slices.Sort(split)
				if !slices.Equal(split, []int{3, 4}) {
					t.Errorf("a split position %s splits %v, want the last two", bad, split)
				}
			}
			if attr := nonFiniteAttr(c.svg(320, 240)); attr != "" {
				t.Errorf("a chart of %s draws %s", bad, attr)
			}
		}
	}
}

// A trendline widens a category axis for its reach only as far as a
// chart reads points, however far it reaches; a split position past
// the points splits them all.
func TestAFarReachStaysWithinTheChartsPoints(t *testing.T) {
	plots := []chartPlot{{series: []chartSeries{{vals: make([]float64, 4), trends: []chartTrend{{forward: 1e300}}}}}}
	if n := categoryCount(plots, 4); n != chartMaxPoints {
		t.Errorf("a trendline reaching 1e300 spans %d categories, want %d", n, chartMaxPoints)
	}
	plots[0].series[0].trends[0].forward = 2.5
	if n := categoryCount(plots, 4); n != 7 {
		t.Errorf("a trendline reaching 2.5 spans %d categories, want 7", n)
	}
	n, err := parseXML([]byte(`<c:ofPieChart ` + chartNS + `><c:splitPos val="1e20"/><c:custSplit/></c:ofPieChart>`))
	if err != nil {
		t.Fatal(err)
	}
	if got := splitPoints(n, []float64{1, 2, 3}); len(got) != 3 || !got[0] || !got[1] || !got[2] {
		t.Errorf("a split position of 1e20 splits %v, want all three", got)
	}
}

// A surface's bands run from its value axis's minimum to its maximum
// in steps of its major unit where it sets them, from a whole major
// unit below its least value where it fixes no minimum, and in round
// steps where it sets no unit or one too fine to band by.
func TestASurfacesBandsFollowItsValueAxis(t *testing.T) {
	part := func(axis string) string {
		return chartPart("", `<c:surfaceChart>`+series(0, "1", quarters, []float64{1, 3, 5, 3}, "")+series(1, "2", quarters, []float64{2, 6, 9, 5}, "")+
			`</c:surfaceChart><c:catAx/><c:valAx>`+axis+`</c:valAx><c:serAx/>`, "r")
	}
	for _, c := range []struct {
		axis string
		want []float64
	}{
		{`<c:scaling><c:min val="0"/><c:max val="12"/></c:scaling><c:majorUnit val="3"/>`, []float64{0, 3, 6, 9, 12}},
		{`<c:majorUnit val="2.5"/>`, []float64{0, 2.5, 5, 7.5, 10}},
		{``, []float64{0, 2, 4, 6, 8, 10}},
		{`<c:majorUnit val="0.001"/>`, []float64{0, 2, 4, 6, 8, 10}},
		{`<c:majorUnit val="NaN"/>`, []float64{0, 2, 4, 6, 8, 10}},
	} {
		root, err := parseXML([]byte(part(c.axis)))
		if err != nil {
			t.Fatal(err)
		}
		ch := readChart(root, ooxmlTheme{})
		if got, ok := surfaceTicks(ch.plots[0], ch.axis); !ok || !slices.Equal(got, c.want) {
			t.Errorf("a surface of axis %s bands at %v, want %v", c.axis, got, c.want)
		}
	}
}

// Error bars that would reach past chartMaxValue say nothing of their
// point.
func TestErrorBarsPastDrawingSayNothing(t *testing.T) {
	for _, c := range []struct {
		e    chartErrors
		vals []float64
	}{
		{chartErrors{kind: "percentage", sides: "both", val: 1e300}, []float64{1e300, 1}},
		{chartErrors{kind: "fixedVal", sides: "plus", val: 1e300}, []float64{1e300, 1}},
		{chartErrors{kind: "stdDev", sides: "both", val: 1}, []float64{1e300, -1e300}},
	} {
		if lo, hi, _ := c.e.span(c.vals, 0, c.vals[0]); !math.IsNaN(lo) || !math.IsNaN(hi) {
			t.Errorf("%+v over %v reaches %g to %g, want nothing", c.e, c.vals, lo, hi)
		}
	}
}

// A chart a sheet's drawing anchors draws over the sheet at the
// anchor's place and size, in the workbook's theme.
func TestASheetsChartDrawsWhereItIsAnchored(t *testing.T) {
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart"`
	book := zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml":     `<workbook ` + xlsxMain + `><sheets><sheet name="Charts" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/></Relationships>`,
		"xl/theme/theme1.xml": `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="x">` +
			`<a:accent1><a:srgbClr val="00AA00"/></a:accent1></a:clrScheme></a:themeElements></a:theme>`,
		"xl/worksheets/sheet1.xml":            `<worksheet ` + xlsxMain + `><sheetData/><drawing r:id="rId1"/></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml": `<xdr:wsDr ` + xdr + `><xdr:twoCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:row>0</xdr:row></xdr:from>` +
			`<xdr:to><xdr:col>5</xdr:col><xdr:row>12</xdr:row></xdr:to><xdr:graphicFrame><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Chart 1"/></xdr:nvGraphicFramePr>` +
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart"><c:chart r:id="rId1"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:twoCellAnchor></xdr:wsDr>`,
		"xl/drawings/_rels/drawing1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart" Target="../charts/chart1.xml"/></Relationships>`,
		"xl/charts/chart1.xml": chartPart("Green", `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`+
			series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+`</c:barChart><c:catAx/><c:valAx/>`, ""),
	})
	d, err := Load(book)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, `<div class="drawing" style="left:0px;top:0px;width:320px;height:240px"><img src="chart`) {
		t.Fatalf("the page places no chart:\n%s", page)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	green := 0
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if c := img.RGBAAt(x, y); c.G > 150 && c.R < 40 && c.B < 40 {
				green++
			}
		}
	}
	if green < 2000 {
		t.Errorf("the page draws %d pixels of the theme's accent, want the chart's bars", green)
	}
}

// A theme without a colour scheme, and a chart without a plot area,
// read as nothing rather than failing.
func TestPartsMissingTheirElementsReadAsNothing(t *testing.T) {
	o := &ooxml{files: map[string]*zip.File{}}
	b := zipOf(t, map[string]string{"t.xml": `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements/></a:theme>`})
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	o.files["t.xml"] = z.File[0]
	if th := o.readTheme("t.xml"); len(th.colors) != 0 || th.minor != "" {
		t.Errorf("an empty theme reads %+v", th)
	}
	root, err := parseXML([]byte(`<c:chartSpace ` + chartNS + `><c:chart/></c:chartSpace>`))
	if err != nil {
		t.Fatal(err)
	}
	if c := readChart(root, ooxmlTheme{}); len(c.plots) != 0 {
		t.Errorf("a chart without a plot area reads %+v", c)
	}
}

// A plot that names the chart's second value axis is measured by it,
// in its own format; a plot naming only the first is not.
func TestAPlotOnTheSecondaryAxisIsMeasuredByIt(t *testing.T) {
	root, err := parseXML([]byte(goldenCharts["chart-combo"]))
	if err != nil {
		t.Fatal(err)
	}
	c := readChart(root, ooxmlTheme{})
	if len(c.plots) != 2 || c.plots[0].secondary || !c.plots[1].secondary {
		t.Fatalf("the plots read as %+v", c.plots)
	}
	if c.secondary == nil || c.secondary.format != "0%" || !c.axis.gridlines || c.secondary.gridlines {
		t.Errorf("the axes read as %+v and %+v", c.axis, c.secondary)
	}
	single, err := parseXML([]byte(goldenCharts["chart-column"]))
	if err != nil {
		t.Fatal(err)
	}
	if c := readChart(single, ooxmlTheme{}); c.secondary != nil {
		t.Errorf("a chart with one value axis has a secondary %+v", c.secondary)
	}
}

// A bar of pie splits off its last points by default, a pie of pie
// those under a value or a percentage, or those it names.
func TestAnOfPieSplitsItsPoints(t *testing.T) {
	vals := []float64{40, 30, 15, 10, 5}
	for _, c := range []struct {
		xml  string
		want []int
	}{
		{`<c:ofPieChart ` + chartNS + `/>`, []int{3, 4}},
		{`<c:ofPieChart ` + chartNS + `><c:splitPos val="3"/></c:ofPieChart>`, []int{2, 3, 4}},
		{`<c:ofPieChart ` + chartNS + `><c:splitType val="val"/><c:splitPos val="12"/></c:ofPieChart>`, []int{3, 4}},
		{`<c:ofPieChart ` + chartNS + `><c:splitType val="percent"/><c:splitPos val="20"/></c:ofPieChart>`, []int{2, 3, 4}},
		{`<c:ofPieChart ` + chartNS + `><c:splitType val="cust"/><c:custSplit><c:secondPiePt val="0"/></c:custSplit></c:ofPieChart>`, []int{0}},
	} {
		n, err := parseXML([]byte(c.xml))
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for i, on := range splitPoints(n, vals) {
			if on {
				got = append(got, i)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s splits %v, want %v", c.xml, got, c.want)
		}
	}
}

// Trendlines fit as Excel fits them: a line and a polynomial exactly
// through points on them, an exponential through its logarithms, and a
// moving average over its period; points that leave a fit undetermined
// leave none.
func TestTrendlinesFitTheirPoints(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 5}
	near := func(f func(float64) float64, x, want float64) bool { return f != nil && math.Abs(f(x)-want) < 1e-6 }
	line := chartTrend{kind: "linear"}.fit(xs, []float64{3, 5, 7, 9, 11})
	if !near(line, 10, 21) {
		t.Error("the linear fit through y = 2x + 1 misses x = 10")
	}
	square := chartTrend{kind: "poly", order: 2}.fit(xs, []float64{1, 4, 9, 16, 25})
	if !near(square, 7, 49) {
		t.Error("the quadratic fit through y = x² misses x = 7")
	}
	exp := chartTrend{kind: "exp"}.fit(xs, []float64{2, 4, 8, 16, 32})
	if !near(exp, 6, 64) {
		t.Error("the exponential fit through y = 2^x misses x = 6")
	}
	if (chartTrend{kind: "exp"}).fit(xs, []float64{1, -1, 2, 3, 4}) != nil {
		t.Error("an exponential fit took a negative value")
	}
	if (chartTrend{kind: "poly", order: 3}).fit([]float64{1, 2}, []float64{1, 2}) != nil {
		t.Error("a cubic fit through two points")
	}
	got := movingAverage([]float64{2, 4, 6, math.NaN(), 10}, 2)
	if !math.IsNaN(got[0]) || got[1] != 3 || got[2] != 5 || got[3] != 6 || got[4] != 10 {
		t.Errorf("the moving average of period 2 is %v", got)
	}
	if lt := logTicks(3, 9000, 10); !slices.Equal(lt, []float64{1, 10, 100, 1000, 10000}) {
		t.Errorf("the log ticks from 3 to 9000 are %v", lt)
	}
}

// Error bars reach a fixed value, a percentage of the value, standard
// errors, or custom amounts either side; standard deviation bars stand
// about the series' mean; one-sided bars reach one side only.
func TestErrorBarsReachAsExcelSays(t *testing.T) {
	vals := []float64{2, 4, 6, 8}
	for _, c := range []struct {
		e              chartErrors
		i              int
		lo, hi, center float64
	}{
		{chartErrors{kind: "fixedVal", sides: "both", val: 1}, 1, 3, 5, 4},
		{chartErrors{kind: "percentage", sides: "plus", val: 50}, 1, 4, 6, 4},
		{chartErrors{kind: "stdDev", sides: "both", val: 1}, 0, 5 - 2.581988897, 5 + 2.581988897, 5},
		{chartErrors{kind: "stdErr", sides: "minus"}, 2, 6 - 1.290994449, 6, 6},
		{chartErrors{kind: "cust", sides: "both", plus: []float64{1, 2}, minus: []float64{3}}, 1, 4, 6, 4},
	} {
		lo, hi, center := c.e.span(vals, c.i, vals[c.i])
		if math.Abs(lo-c.lo) > 1e-6 || math.Abs(hi-c.hi) > 1e-6 || center != c.center {
			t.Errorf("%+v at point %d reaches %g to %g about %g, want %g to %g about %g", c.e, c.i, lo, hi, center, c.lo, c.hi, c.center)
		}
	}
}

// A scatter series whose x values are texts places its points at 1, 2,
// 3 as Excel does, and a missing cache reads as none rather than as no
// points.
func TestTextXValuesCountFromOne(t *testing.T) {
	if cachedNumbers(nil) != nil {
		t.Error("no cache reads as an empty one")
	}
	xml := chartPart("", `<c:scatterChart><c:ser><c:idx val="0"/><c:xVal><c:strRef><c:strCache><c:ptCount val="3"/>`+
		`<c:pt idx="0"><c:v>a</c:v></c:pt><c:pt idx="1"><c:v>b</c:v></c:pt><c:pt idx="2"><c:v>c</c:v></c:pt></c:strCache></c:strRef></c:xVal>`+
		`<c:yVal>`+numCache([]float64{5, 6, 7})+`</c:yVal></c:ser></c:scatterChart>`, "")
	root, err := parseXML([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	if xs := readChart(root, ooxmlTheme{}).plots[0].series[0].xs; !slices.Equal(xs, []float64{1, 2, 3}) {
		t.Errorf("text x values place points at %v", xs)
	}
}

// themeWithAccent is a theme part whose first accent is hex.
func themeWithAccent(hex string) string {
	return `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="x">` +
		`<a:accent1><a:srgbClr val="` + hex + `"/></a:accent1></a:clrScheme></a:themeElements></a:theme>`
}

// greenPixels counts the pixels of a document's first page in the
// green its theme's accent is.
func greenPixels(t *testing.T, d *Document) int {
	t.Helper()
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			if c := img.RGBAAt(x, y); c.G > 150 && c.R < 40 && c.B < 40 {
				n++
			}
		}
	}
	return n
}

const columnChart = `<c:barChart><c:barDir val="col"/><c:grouping val="clustered"/>`

// A document's charts draw where it puts them, in its theme: inline in
// a Word document's text, and on a slide at its frame.
func TestDocumentsAndSlidesDrawTheirCharts(t *testing.T) {
	rel := func(id, kind, target string) string {
		return `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + kind + `" Target="` + target + `"/>`
	}
	chart := chartPart("", columnChart+series(0, "S", quarters, []float64{1, 2, 3, 4}, "")+`</c:barChart><c:catAx/><c:valAx/>`, "")
	graphic := `<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/chart">` +
		`<c:chart xmlns:c="http://schemas.openxmlformats.org/drawingml/2006/chart" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" r:id="rIdC"/></a:graphicData></a:graphic>`
	word := zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
			`<w:body><w:p><w:r><w:t>Before</w:t></w:r></w:p><w:p><w:r><w:drawing><wp:inline><wp:extent cx="3048000" cy="2286000"/>` + graphic +
			`</wp:inline></w:drawing></w:r></w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + rel("rIdC", "chart", "charts/chart1.xml") + rel("rIdT", "theme", "theme/theme1.xml") + `</Relationships>`,
		"word/charts/chart1.xml":       chart,
		"word/theme/theme1.xml":        themeWithAccent("00AA00"),
	})
	d, err := Load(word)
	if err != nil {
		t.Fatal(err)
	}
	if svg, err := d.Read("chart1.svg"); err != nil || !strings.Contains(string(svg), `width="320" height="240"`) {
		t.Errorf("the document's chart part is %.80s, %v", svg, err)
	}
	if n := greenPixels(t, d); n < 2000 {
		t.Errorf("the document draws %d pixels of its theme's accent, want its chart's bars", n)
	}
	const p = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	slides := zipOf(t, map[string]string{
		"[Content_Types].xml":             `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml":            `<p:presentation ` + p + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst><p:sldSz cx="9144000" cy="6858000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + rel("rId1", "slide", "slides/slide1.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml": `<p:sld ` + p + `><p:cSld><p:spTree><p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="Chart"/></p:nvGraphicFramePr>` +
			`<p:xfrm><a:off x="952500" y="952500"/><a:ext cx="4572000" cy="3429000"/></p:xfrm>` + graphic + `</p:graphicFrame></p:spTree></p:cSld></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels":             `<Relationships ` + relsNS + `>` + rel("rIdC", "chart", "../charts/chart1.xml") + rel("rIdL", "slideLayout", "../slideLayouts/slideLayout1.xml") + `</Relationships>`,
		"ppt/charts/chart1.xml":                        chart,
		"ppt/slideLayouts/slideLayout1.xml":            `<p:sldLayout ` + p + `><p:cSld><p:spTree/></p:cSld></p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<Relationships ` + relsNS + `>` + rel("rIdM", "slideMaster", "../slideMasters/slideMaster1.xml") + `</Relationships>`,
		"ppt/slideMasters/slideMaster1.xml":            `<p:sldMaster ` + p + `><p:cSld><p:spTree/></p:cSld></p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<Relationships ` + relsNS + `>` + rel("rIdT", "theme", "../theme/theme1.xml") + `</Relationships>`,
		"ppt/theme/theme1.xml":                         themeWithAccent("00AA00"),
	})
	d, err = Load(slides)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil || !strings.Contains(string(b), `left:100px;top:100px;width:480px;height:360px"><img src="chart`) {
		t.Fatalf("the slide places no chart at its frame: %s, %v", b, err)
	}
	if n := greenPixels(t, d); n < 4000 {
		t.Errorf("the slide draws %d pixels of its master's theme's accent, want its chart's bars", n)
	}
}
