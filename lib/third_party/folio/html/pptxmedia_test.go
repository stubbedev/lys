package html

import (
	"image/color"
	"strings"
	"testing"
)

// mediaDeck is a slide holding a video as PowerPoint writes one: a
// picture whose fill is the video's poster frame, red, its media linked
// and embedded beside it, and a click on it playing it.
func mediaDeck(t *testing.T) []byte {
	t.Helper()
	pic := `<p:pic><p:nvPicPr><p:cNvPr id="4" name="clip.mp4"><a:hlinkClick r:id="" action="ppaction://media"/></p:cNvPr><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr>` +
		`<p:nvPr><a:videoFile r:link="rIdV"/><p:extLst><p:ext uri="{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}"><p14:media xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" r:embed="rIdM"/></p:ext></p:extLst></p:nvPr></p:nvPicPr>` +
		`<p:blipFill><a:blip r:embed="rIdP"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>` + xfrm(80, 60, 320, 180) + `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
	return slideDeck(t, pic, pptxRel("rIdV", "video", "../media/clip.mp4")+pptxRel("rIdM", "media", "../media/clip.mp4")+pptxRel("rIdP", "image", "../media/poster.png"),
		map[string]string{"ppt/media/clip.mp4": "not a video", "ppt/media/poster.png": string(pngOf(t, 16, 9, color.NRGBA{R: 255, A: 255}))})
}

// A slide's video shows its poster frame where it lies, and its click,
// which plays it, leads nowhere on the page.
func TestASlidesVideoShowsItsPosterFrame(t *testing.T) {
	d, err := Load(mediaDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, `left:80px;top:60px;width:320px;height:180px"><img src="ppt/media/poster.png"`) {
		t.Errorf("the slide shows no poster frame:\n%s", page)
	}
	if strings.Contains(page, "<a ") || strings.Contains(page, "clip.mp4\"") {
		t.Errorf("the video's click leads somewhere:\n%s", page)
	}
}
