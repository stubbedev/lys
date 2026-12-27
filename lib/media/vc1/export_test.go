package vc1

// FollowFFmpeg makes the decoder treat the Main profile as ffmpeg does,
// which departs from the standard there: it scales direct vectors without
// the pullback of figure 68 and deblocks P pictures without the exceptions
// of 8.6.4.1, as in the Advanced profile.
func (d *Decoder) FollowFFmpeg() { d.seq.exceptions = false }
