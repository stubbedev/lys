package html

// diagramDrawing is the shape tree of the drawing a diagram (SmartArt)
// was last drawn as, which the part from holds through the relIds of
// the diagram's graphic data: its data part names the drawing part
// (dsp:dataModelExt), whose relationship from holds; nil for a diagram
// with no drawing, which a layout engine would have to draw.
func (o *ooxml) diagramDrawing(from string, relIds *xnode) *xnode {
	if relIds == nil {
		return nil
	}
	data := o.target(from, relIds.rel("dm"))
	if data == "" {
		return nil
	}
	root, err := o.part(data)
	if err != nil {
		return nil
	}
	var id string
	for _, ext := range root.child("extLst").all("ext") {
		if n := ext.child("dataModelExt"); n != nil {
			id = n.at("relId")
		}
	}
	drawing := o.target(from, id)
	if drawing == "" {
		return nil
	}
	d, err := o.part(drawing)
	if err != nil {
		return nil
	}
	return d.child("spTree")
}
