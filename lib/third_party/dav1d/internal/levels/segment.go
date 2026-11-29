package levels

// SegmentationData is dav1d's Dav1dSegmentationData: one segment's features.
type SegmentationData struct {
	DeltaQ                                   int16
	DeltaLfYV, DeltaLfYH, DeltaLfU, DeltaLfV int8
	Ref                                      int8
	Skip                                     bool
	Globalmv                                 bool
}

// SegmentationDataSet is dav1d's Dav1dSegmentationDataSet.
type SegmentationDataSet struct {
	D               [MaxSegments]SegmentationData
	Preskip         bool
	LastActiveSegID int8
}

// LoopfilterModeRefDeltas is dav1d's Dav1dLoopfilterModeRefDeltas.
type LoopfilterModeRefDeltas struct {
	ModeDelta [2]int8
	RefDelta  [TotalRefsPerFrame]int8
}
