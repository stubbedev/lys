// SPDX-License-Identifier: LGPL-2.1-or-later

// Package ffmpeg holds what the decoders ported from FFmpeg share.
package ffmpeg

// Sound is the format of a sound stream as the WAVEFORMATEX of its container
// states it, which the Windows Media Audio decoders are configured by.
type Sound struct {
	SampleRate, Channels int
	// ByteRate is the average bytes a second, BlockAlign the bytes of a
	// packet and BitsPerSample the size of a decoded sample.
	ByteRate, BlockAlign, BitsPerSample int
	// Extra is what follows the WAVEFORMATEX.
	Extra []byte
}
