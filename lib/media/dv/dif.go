package dv

const (
	sectionSubcode = 1
	sectionVAUX    = 2
	sectionAudio   = 3
	sectionVideo   = 4
	// LeadBytes is how much of a DIF frame IsDIF looks at: a DIF
	// sequence up to its first video block.
	LeadBytes = 8 * difBlockBytes
	// MaxDIFBytes is the size of the largest DIF frame, DVCPRO HD's at 50
	// fields a second.
	MaxDIFBytes = hdChannels * sequences50Hz * difSequenceBytes

	rateDen60Hz = 1001
)

// leadIDs are the section and block number of the blocks a DIF sequence
// opens with (BT.1618-1 § 1.4 and Table 2).
var leadIDs = [LeadBytes / difBlockBytes][2]byte{
	{sectionHeader, 0},
	{sectionSubcode, 0},
	{sectionSubcode, 1},
	{sectionVAUX, 0},
	{sectionVAUX, 1},
	{sectionVAUX, 2},
	{sectionAudio, 0},
	{sectionVideo, 0},
}

// IsDIF reports whether head, the first LeadBytes of a stream, are the
// start of a DIF frame.
func IsDIF(head []byte) bool {
	if len(head) < LeadBytes {
		return false
	}
	for i, want := range leadIDs {
		id := head[i*difBlockBytes:]
		if id[0]>>sectionShift != want[0] || id[1]>>dseqShift != 0 || id[2] != want[1] {
			return false
		}
	}
	return true
}

// DIFFrame describes the DIF frames of a stream.
type DIFFrame struct {
	System System
	// Bytes is a frame's size, Width and Height that of its pictures.
	Bytes, Width, Height int
	// RateNum over RateDen is the DIF frames a second, each of which
	// carries VideoFrames.
	RateNum, RateDen int
	VideoFrames      int
}

// Describe describes the DIF frames of a stream by its start, of which
// data holds MaxDIFBytes, or all when it is shorter: a frame has as many
// DIF channels as follow each other by their numbers (SMPTE 370M Table
// 5), so a 720-line stream may hold its two video frames in one DIF
// frame or in one each.
func Describe(data []byte) (DIFFrame, error) {
	s, err := systemOf(data)
	if err != nil {
		return DIFFrame{}, err
	}
	spec := systems[s]
	channelBytes := spec.sequences * difSequenceBytes
	channels := 1
	for ; channels < hdChannels && (channels+1)*channelBytes <= len(data); channels++ {
		id := data[channels*channelBytes:]
		if id[0]>>sectionShift != sectionHeader || id[1]>>dseqShift != 0 || (id[1]&fscBit != 0) != (channels%2 == 1) || (id[1]&fspBit != 0) != (channels < 2) {
			break
		}
	}
	videoFrames := 1
	if spec.videoFrames > 1 && channels == spec.videoFrames*spec.channels[1] {
		videoFrames = spec.videoFrames
	}
	if channels < spec.channels[0] || channels > videoFrames*spec.channels[1] || channels*channelBytes > len(data) {
		return DIFFrame{}, invalid("%d channels of a %v stream of %d bytes or more", channels, s, len(data))
	}
	f := DIFFrame{
		System: s, Bytes: channels * channelBytes, Width: spec.width, Height: spec.lines,
		RateNum: 30000, RateDen: rateDen60Hz, VideoFrames: videoFrames,
	}
	if spec.sequences == sequences50Hz {
		f.RateNum, f.RateDen = 25, 1
	}
	f.RateNum *= spec.videoFrames / videoFrames
	return f, nil
}
