package html

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const chartexNS = `xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`

// lvl is a chartex data level of points.
func lvl[T any](pts []T) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<cx:lvl ptCount="%d">`, len(pts))
	for i, p := range pts {
		fmt.Fprintf(&b, `<cx:pt idx="%d">%v</cx:pt>`, i, p)
	}
	return b.String() + `</cx:lvl>`
}

// chartexPart is a chartex part of one data set (category levels,
// leaves first, and values) and series of the layouts with their
// layout properties, under title.
func chartexPart(title string, cats [][]string, vals []float64, legend string, series ...string) string {
	var data strings.Builder
	data.WriteString(`<cx:chartData><cx:data id="0">`)
	if len(cats) > 0 {
		data.WriteString(`<cx:strDim type="cat">`)
		for _, c := range cats {
			data.WriteString(lvl(c))
		}
		data.WriteString(`</cx:strDim>`)
	}
	data.WriteString(`<cx:numDim type="val">` + lvl(vals) + `</cx:numDim></cx:data></cx:chartData>`)
	t := ""
	if title != "" {
		t = `<cx:title><cx:tx><cx:txData><cx:v>` + title + `</cx:v></cx:txData></cx:tx></cx:title>`
	}
	l := ""
	if legend != "" {
		l = `<cx:legend pos="` + legend + `"/>`
	}
	return `<cx:chartSpace ` + chartexNS + `>` + data.String() + `<cx:chart>` + t + `<cx:plotArea><cx:plotAreaRegion>` +
		strings.Join(series, "") + `</cx:plotAreaRegion></cx:plotArea>` + l + `</cx:chart></cx:chartSpace>`
}

// cxTitle is a chartex title of text.
func cxTitle(text string) string {
	return `<cx:title><cx:tx><cx:txData><cx:v>` + text + `</cx:v></cx:txData></cx:tx></cx:title>`
}

// cxSeries is a chartex series of layout over data set 0.
func cxSeries(layout, name, pr string) string {
	return `<cx:series layoutId="` + layout + `"><cx:tx><cx:txData><cx:v>` + name + `</cx:v></cx:txData></cx:tx><cx:dataId val="0"/><cx:layoutPr>` + pr + `</cx:layoutPr></cx:series>`
}

var scores = []float64{52, 61, 64, 66, 68, 70, 71, 73, 74, 75, 77, 78, 80, 83, 85, 88, 91, 97}

var goldenChartex = map[string]string{
	"chartex-waterfall": chartexPart("Cash", [][]string{{"Start", "Sales", "Costs", "Tax", "End"}}, []float64{100, 60, -45, -10, 105}, "t",
		cxSeries("waterfall", "Cash", `<cx:subtotals><cx:idx val="0"/><cx:idx val="4"/></cx:subtotals>`)),
	"chartex-histogram": chartexPart("Scores", nil, scores, "",
		cxSeries("clusteredColumn", "Scores", `<cx:binning intervalClosed="r"><cx:binSize val="10"/></cx:binning>`)),
	"chartex-pareto": chartexPart("Defects", [][]string{{"Scratch", "Dent", "Crack", "Stain", "Other"}}, []float64{12, 40, 7, 25, 3}, "",
		cxSeries("clusteredColumn", "Count", ""), `<cx:series layoutId="paretoLine" ownerIdx="0"><cx:axisId val="2"/></cx:series>`),
	"chartex-funnel": chartexPart("", [][]string{{"Visits", "Signups", "Trials", "Buys"}}, []float64{1000, 420, 180, 75}, "",
		cxSeries("funnel", "Stages", "")),
	"chartex-axis-titles": strings.Replace(chartexPart("Defects", [][]string{{"Scratch", "Dent", "Crack", "Stain", "Other"}}, []float64{12, 40, 7, 25, 3}, "",
		cxSeries("clusteredColumn", "Count", ""), `<cx:series layoutId="paretoLine" ownerIdx="0"><cx:axisId val="2"/></cx:series>`),
		`</cx:plotAreaRegion>`, `</cx:plotAreaRegion><cx:axis id="0"><cx:catScaling/>`+cxTitle("Defect")+`</cx:axis><cx:axis id="1"><cx:valScaling/>`+cxTitle("Count")+
			`</cx:axis><cx:axis id="2"><cx:valScaling/>`+cxTitle("Share")+`</cx:axis>`, 1),
	"chartex-box": chartexPart("", [][]string{{"A", "A", "A", "A", "A", "A", "A", "B", "B", "B", "B", "B", "B", "B"}},
		[]float64{3, 5, 6, 7, 8, 9, 25, 10, 12, 13, 15, 16, 18, 19}, "", cxSeries("boxWhisker", "Runs", `<cx:statistics quartileMethod="exclusive"/>`)),
	"chartex-treemap": chartexPart("", [][]string{{"Apples", "Pears", "Kale", "Leeks", "Peas", "Rice"}, {"Fruit", "Fruit", "Veg", "Veg", "Veg", "Grain"}},
		[]float64{30, 20, 15, 10, 8, 17}, "r", cxSeries("treemap", "Food", "")),
	"chartex-sunburst": chartexPart("", [][]string{{"Apples", "Pears", "Kale", "Leeks", "Peas", "Rice"}, {"Fruit", "Fruit", "Veg", "Veg", "Veg", "Grain"}},
		[]float64{30, 20, 15, 10, 8, 17}, "", cxSeries("sunburst", "Food", "")),
}

// Each chartex chart draws from the data its part keeps as its golden:
// a waterfall with its subtotals, a histogram binned by size, a Pareto
// chart sorted under its cumulative line, one with its category, count
// and percentage axes titled, a funnel, box and whiskers with an
// outlier, a treemap and a sunburst.
func TestChartexChartsDrawAsTheirGoldens(t *testing.T) {
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range goldenChartex {
			if !yield(k) {
				return
			}
		}
	}) {
		root, err := parseXML([]byte(goldenChartex[name]))
		if err != nil {
			t.Fatal(err)
		}
		drawing, ok := chartexSVG(root, ooxmlTheme{colors: map[string]string{}}, 360, 240)
		if !ok {
			t.Fatalf("%s draws nothing", name)
		}
		checkChartGolden(t, name, drawing)
	}
}

// Quartiles come out as Excel's QUARTILE.EXC and QUARTILE.INC.
func TestQuartilesAreExcels(t *testing.T) {
	v := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	for _, c := range []struct {
		inclusive bool
		q1, m, q3 float64
	}{{false, 2.75, 5.5, 8.25}, {true, 3.25, 5.5, 7.75}} {
		q1, m, q3 := quartiles(v, c.inclusive)
		if math.Abs(q1-c.q1) > 1e-9 || m != c.m || math.Abs(q3-c.q3) > 1e-9 {
			t.Errorf("inclusive %v: %g %g %g, want %g %g %g", c.inclusive, q1, m, q3, c.q1, c.m, c.q3)
		}
	}
}

// A histogram's bins hold the values that fall in them, closed on the
// right but for the first after no underflow bin, with underflow and
// overflow bins where the binning names them, as Excel labels them.
func TestHistogramBinsCountTheirValues(t *testing.T) {
	pr, err := parseXML([]byte(`<cx:layoutPr ` + chartexNS + `><cx:binning intervalClosed="r"><cx:binSize val="10"/><cx:underflow>60</cx:underflow><cx:overflow>90</cx:overflow></cx:binning></cx:layoutPr>`))
	if err != nil {
		t.Fatal(err)
	}
	cats, counts := histogramBins(chartexSeries{pr: pr, data: chartexData{vals: scores}})
	if want := []string{"≤60", "(60, 70]", "(70, 80]", "(80, 90]", ">90"}; !slices.Equal(cats, want) {
		t.Errorf("the bins are %q, want %q", cats, want)
	}
	total := 0.0
	for _, c := range counts {
		total += c
	}
	if total != float64(len(scores)) || counts[0] != 1 || counts[len(counts)-1] != 2 {
		t.Errorf("the bins hold %v", counts)
	}
}

// A histogram's underflow and overflow that are no number it draws, an
// overflow not above its underflow, and a bin size that is none make no
// bins of their own; a bin size too small for its values widens to keep
// within histogramMaxBins; every value is counted, in bins that are
// numbers and cover them.
func TestHistogramBinsOfNumbersPastDrawing(t *testing.T) {
	for _, bin := range []string{
		`<cx:underflow>NaN</cx:underflow><cx:overflow>Inf</cx:overflow>`,
		`<cx:underflow>-Inf</cx:underflow><cx:overflow>1e309</cx:overflow><cx:binSize val="NaN"/>`,
		`<cx:underflow>auto</cx:underflow><cx:overflow>auto</cx:overflow><cx:binSize val="Inf"/>`,
		`<cx:underflow>90</cx:underflow><cx:overflow>60</cx:overflow>`,
		`<cx:binSize val="1e-300"/>`,
	} {
		pr, err := parseXML([]byte(`<cx:layoutPr ` + chartexNS + `><cx:binning intervalClosed="r">` + bin + `</cx:binning></cx:layoutPr>`))
		if err != nil {
			t.Fatal(err)
		}
		cats, counts := histogramBins(chartexSeries{pr: pr, data: chartexData{vals: scores}})
		total := 0.0
		for _, c := range counts {
			total += c
		}
		if total != float64(len(scores)) || len(counts) > histogramMaxBins+2 || len(cats) != len(counts) {
			t.Errorf("%s: %d bins hold %g of %d values", bin, len(counts), total, len(scores))
		}
		for _, c := range cats {
			if strings.Contains(c, "NaN") || strings.Contains(c, "Inf") || strings.HasPrefix(c, "≤") || strings.HasPrefix(c, ">") {
				t.Errorf("%s: a bin %q", bin, c)
			}
		}
		last := cats[len(cats)-1]
		_, upper, _ := strings.Cut(strings.Trim(last, "[]()"), ", ")
		if v, err := strconv.ParseFloat(upper, 64); err != nil || v < 97 {
			t.Errorf("%s: the last bin %q stops short of 97", bin, last)
		}
	}
}

// A squarified treemap gives each node an area as large as its share
// of the whole, and the tiles fill the rectangle.
func TestATreemapsTilesAreTheirShare(t *testing.T) {
	nodes := []*chartexNode{{name: "a", sum: 6}, {name: "b", sum: 6}, {name: "c", sum: 4}, {name: "d", sum: 3}, {name: "e", sum: 2}, {name: "f", sum: 2}, {name: "g", sum: 1}}
	tiles := squarify(nodes, 0, 0, 6, 4)
	area := 0.0
	for i, r := range tiles {
		if a := r[2] * r[3]; math.Abs(a-nodes[i].sum) > 1e-9 {
			t.Errorf("%s takes %g, want %g", nodes[i].name, a, nodes[i].sum)
		}
		area += r[2] * r[3]
	}
	if math.Abs(area-24) > 1e-9 {
		t.Errorf("the tiles cover %g of 24", area)
	}
}

// A malformed chartex part draws what it can, never fails, and never
// writes a coordinate that is no number.
func FuzzChartex(f *testing.F) {
	for _, c := range goldenChartex {
		f.Add([]byte(c))
	}
	f.Add([]byte(chartexPart("", nil, scores, "", cxSeries("clusteredColumn", "S",
		`<cx:binning intervalClosed="l"><cx:binCount val="7"/><cx:underflow>60</cx:underflow><cx:overflow>NaN</cx:overflow></cx:binning>`))))
	f.Add([]byte(chartexPart("", nil, scores, "", cxSeries("clusteredColumn", "S", `<cx:binning><cx:binSize val="1e-300"/><cx:underflow>auto</cx:underflow></cx:binning>`))))
	f.Add([]byte(regionMapPart(true)))
	f.Fuzz(func(t *testing.T, data []byte) {
		root, err := parseXML(data)
		if err != nil {
			return
		}
		drawing, _ := chartexSVG(root, ooxmlTheme{colors: map[string]string{}}, 200, 120)
		if bad := nonFiniteAttr(drawing); bad != "" {
			t.Errorf("the chart draws %s", bad)
		}
	})
}

// A markup compatibility choice stands for its Choice's content, else
// its Fallback's; anything else for itself.
func TestAChoiceStandsForItsContent(t *testing.T) {
	for xml, want := range map[string]string{
		`<mc:AlternateContent xmlns:mc="m"><mc:Choice Requires="cx1"><xdr:twoCellAnchor xmlns:xdr="x"/></mc:Choice><mc:Fallback><xdr:oneCellAnchor xmlns:xdr="x"/></mc:Fallback></mc:AlternateContent>`: "twoCellAnchor",
		`<mc:AlternateContent xmlns:mc="m"><mc:Choice Requires="cx1"/><mc:Fallback><xdr:oneCellAnchor xmlns:xdr="x"/></mc:Fallback></mc:AlternateContent>`:                                              "oneCellAnchor",
		`<xdr:absoluteAnchor xmlns:xdr="x"/>`: "absoluteAnchor",
	} {
		n, err := parseXML([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		if got := chosen(n).name; got != want {
			t.Errorf("%s stands for %s, want %s", xml, got, want)
		}
	}
}
