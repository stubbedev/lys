# Media

## Video encoding

`gpu.Encoder` encodes H.264 and H.265 on the device's hardware: its Vulkan video
queue, else its VA-API driver ([needs libva](/lib/overview#native-libraries)).
`Backend` reports `VulkanVideo` or `VAAPI`.

```go
package main

import (
	"log"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/xdg"
)

func main() {
	dev, err := gpu.Open(xdg.OS)
	if err != nil {
		log.Fatal(err)
	}
	defer dev.Close()
	if !slices.Contains(dev.Codecs(), gpu.H264) {
		log.Fatal("this device does not encode H.264")
	}

	enc, err := dev.NewEncoder(gpu.EncoderConfig{
		Codec:       gpu.H264,
		Width:       1920,
		Height:      1080,
		FrameRate:   60,
		KeyInterval: 120,
		QP:          20,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer enc.Close()

	modifiers, err := dev.ExportModifiers(fourcc.ARGB8888)
	if err != nil {
		log.Fatal(err)
	}
	frame, err := dev.NewBuffer(1920, 1080, fourcc.ARGB8888, modifiers)
	if err != nil {
		log.Fatal(err)
	}
	defer frame.Close()

	packets, err := enc.Encode(frame, time.Second/60)
	if err != nil {
		log.Fatal(err)
	}
	rest, err := enc.Flush()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s: %d packets", enc.Backend(), len(packets)+len(rest))
}
```

`EncoderConfig`:

| Field | Effect |
| --- | --- |
| `Codec` | `H264` or `H265` |
| `Width`, `Height` | Frame size (after `Transform`) |
| `FrameRate` | Nominal rate, for the stream's level; frames may arrive at any time |
| `KeyInterval` | Frames between keyframes |
| `Source` | Region of the buffer to read; zero reads all of it |
| `Transform` | The captured output's `wl_output` transform, undone by the encoder |
| `QP` | Constant quantiser, 0 (best) to 51. Devices without constant-QP coding use a matching bitrate |

- The source is a `Buffer`; pass `frame.Dmabuf()` to [`capture`](/lib/wayland#capture)
  to fill it. You may write to it again when `Encode` returns.
- `SetOverlay` draws a picture over the frames.
- An `Encoder` belongs to one goroutine.
- Each `Packet` is one Annex-B access unit without parameter sets.
  `ParameterSets` returns those as NAL units without start codes, the form
  `media/mux` takes.
- `NewEncoder` fails with `ErrNoVideoEncoder` when no backend encodes the codec.
- A hung GPU ends a wait with `ErrTimeout`. The frame stays in flight, and a
  later `Encode` or `Flush` returns its packet.

## Video decoding

`gpu.VideoDecoder` decodes H.264, H.265, AV1 and VP9 on the device's Vulkan
video queue. It takes [`demux`](#media-demux) packets in decode order and returns
frames in presentation order, which a `Pass` draws with `DrawFrame`.

```go
package main

import (
	"errors"
	"io"
	"log"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/xdg"
)

func main() {
	dev, err := gpu.Open(xdg.OS)
	if err != nil {
		log.Fatal(err)
	}
	defer dev.Close()
	file, err := demux.OpenFile("clip.mp4")
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	track := file.Tracks()[0]
	dec, err := dev.NewVideoDecoder(track)
	if errors.Is(err, gpu.ErrNoVideoDecoder) {
		log.Fatal(file.Unsupported(track.Index))
	}
	if err != nil {
		log.Fatal(err)
	}
	defer dec.Close()
	if err := file.Select(track.Index); err != nil {
		log.Fatal(err)
	}
	show := func() {
		for frame := dec.Next(); frame != nil; frame = dec.Next() {
			// pass.DrawFrame(frame, ...) at frame.PTS().
			frame.Release()
		}
	}
	for {
		p, err := file.ReadPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		if err := dec.Decode(p); err != nil {
			log.Fatal(err)
		}
		show()
	}
	dec.Flush()
	show()
}
```

| Codec | Decodes | Refused with `ErrNoVideoDecoder` |
| --- | --- | --- |
| H.264 | Baseline, Main and High, 8-bit 4:2:0, progressive and interlaced | High 10, 4:2:2 and 4:4:4; some interlaced reference layouts |
| H.265 | Main and Main 10; 12-bit and 4:4:4 where the device has them | 4:2:2 |
| AV1 | Main, 8 and 10 bits, with film grain | High and Professional; superres frames that predict from others |
| VP9 | Profile 0; profile 2 at 10 bits, and at 12 where the device has it | Profiles 1 and 3 |

- `DecodeCodecs` lists what the device decodes. Every refusal wraps
  `ErrNoVideoDecoder` and says what the stream is; a malformed stream is another
  error.
- `Decode` takes one packet and does not wait for the GPU. Hold the next packet
  back while `Busy`.
- `Next` returns nil until more packets complete a frame. `Flush` returns the
  frames held for reordering at the end of the track.
- `Release` each frame. At most 8 may be held at once; `Close` releases them all.
- To seek, `Reset` the decoder, `Seek` the file, and drop the frames before the
  target.
- Interlaced frames come out woven. `VideoFrame.FieldOrder` says which field is
  earlier; nothing deinterlaces.
- `VideoFrame.ReadRGBA(size)` reads a frame back, scaled on the GPU.
- A `VideoDecoder` belongs to its device's goroutine.

Driver limits:

- **Intel (Mesa ANV)** decodes only with `ANV_DEBUG=video-decode` set, and AV1
  frames that reuse another frame's segment map are refused.
- **AMD (RADV)** refuses H.264 MBAFF streams of a few unusual widths, such as 272,
  and interlaced pictures that reorder more reference fields than it decodes from.
- **lavapipe** decodes nothing.

## media/mux

`mux` writes timestamped H.264, H.265 and Opus samples into fragmented MP4
(`NewMP4`) and Matroska (`NewMKV`). The [Opus example](#media-opus) writes a file.

- Video samples are Annex-B access units without B-frames. Audio samples are
  single Opus packets at 48 kHz.
- PTS must strictly increase within a track, on a clock shared by all tracks. A
  sample lasts until the next one.
- Whole fragments or clusters are written at once, so a truncated file plays up
  to the last one written.

## media/demux

`demux` reads the tracks and packets of media files, with seeking and cover art.
The [decoding example](#video-decoding) reads a file with it.

| Container | Notes |
| --- | --- |
| MP4 (ISOBMFF) | `moov` first or last, and fragmented |
| Matroska, WebM | Scans the clusters once when a file has no Cues |
| Ogg | Vorbis, Opus and FLAC, multiplexed streams; a chained file is an error |
| FLAC, MPEG audio, ADTS | Bare streams of one track |
| WAV, AIFF, CAF | Uncompressed sound; Apple Lossless in CAF |
| AVI, FLV, ASF, raw DV | |
| MPEG transport and program streams | Bare MPEG video included |

| Call | Does |
| --- | --- |
| `OpenFile` | Opens a file |
| `File.Tracks` | Codec, frame size, sample rate, channels, codec config, delay and pre-roll of each track |
| `File.Select` | Reads only the named tracks |
| `File.ReadPacket` | The next packet in file order, with PTS, duration and key flag |
| `File.Seek` | Lands on a keyframe |
| `File.Cover`, `File.Tags` | The embedded cover art, as stored; the title, artist and album |
| `File.Unsupported` | An error naming a track's codec, when lys cannot decode it |

- Drop `Track.CodecDelay` from the start of the decoded sound.
- Malformed input wraps `ErrMalformed`; any other format is `ErrUnknownFormat`.

## Audio decoders

Each decoder takes what `demux` reports for its track and returns interleaved
signed 16-bit samples:

```go
dec, err := flac.NewDecoder(track.Config)
if err != nil {
	return err
}
pcm, err := dec.Decode(nil, packet.Data)
```

| Package | `NewDecoder` takes | Decodes |
| --- | --- | --- |
| [`flac`](#media-flac) | `track.Config` | FLAC (RFC 9639) |
| [`mp3`](#media-mp3) | `track.SampleRate`, `track.Channels` | MPEG-1, 2 and 2.5 audio, Layers I, II and III |
| [`aac`](#media-aac) | `track.Config` | AAC-LC |
| [`vorbis`](#media-vorbis) | The three headers, from `demux.XiphHeaders(track.Config)` | Vorbis I |
| [`opus`](#media-opus) | `track.Config`, the OpusHead | Opus (RFC 6716) |

`Reset` a decoder after a seek.

### media/flac

```go
dec, err := flac.NewDecoder(track.Config)
```

- 4 to 32 bits a sample and up to eight channels. Deeper samples keep their 16 most
  significant bits.
- A frame that breaks the format wraps `ErrInvalidFrame`.

### media/mp3

```go
dec, err := mp3.NewDecoder(track.SampleRate, track.Channels)
```

- Every stereo mode, block type and constant or variable bitrate. Free-format
  streams do not demux.
- A broken frame wraps `ErrInvalidFrame`.
- The output keeps the 529 samples of delay that Layer III synthesis adds.
- The Huffman trees, band widths and synthesis constants are minimp3's (CC0).

### media/aac

```go
dec, err := aac.NewDecoder(track.Config)
```

- Channel configurations 1 to 7 (mono to 7.1), centre first, then the front
  pair, the surround pairs and LFE.
- `ErrUnsupported` names what a stream needs beyond LC, such as HE-AAC. Implicitly
  signalled SBR decodes as its LC core. Malformed input wraps `ErrInvalid`.

### media/vorbis

`vorbis.Decode` reads the first Vorbis stream of a whole Ogg file:

```go
sound, err := vorbis.Decode(data)
if err != nil {
	return err
}
fmt.Println(sound.SampleRate, sound.Channels, sound.Frames())
```

`NewDecoder` takes the packets of a container instead:

```go
id, comment, setup, err := demux.XiphHeaders(track.Config)
if err != nil {
	return err
}

dec, err := vorbis.NewDecoder(id, comment, setup)
```

It takes any channel count. Errors are `ErrNotVorbis`, `ErrCorrupt` and
`ErrTruncated`.

### media/opus

`opus` also encodes, 20 ms fullband CELT frames from 48 kHz PCM in one or two
channels, at `CBR` or `ConstrainedVBR`:

```go
package main

import (
	"log"
	"os"
	"time"

	"github.com/stubbedev/lys/lib/media/mux"
	"github.com/stubbedev/lys/lib/media/opus"
)

func main() {
	const channels = 2
	enc, err := opus.NewEncoder(channels, 128000, opus.CBR)
	if err != nil {
		log.Fatal(err)
	}

	out, err := os.Create("silence.mp4")
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()
	m, err := mux.NewMP4(out, mux.Opus{Channels: channels, PreSkip: opus.PreSkip})
	if err != nil {
		log.Fatal(err)
	}

	pcm := make([]int16, opus.FrameSize*channels)
	frame := time.Second * opus.FrameSize / opus.SampleRate
	for i := range 50 {
		packet, err := enc.Encode(nil, pcm)
		if err != nil {
			log.Fatal(err)
		}
		sample := mux.Sample{Track: 0, PTS: time.Duration(i) * frame, Data: packet}
		if err := m.WriteSample(sample); err != nil {
			log.Fatal(err)
		}
	}
	if err := m.Close(); err != nil {
		log.Fatal(err)
	}
}
```

- `AppendHead` writes the stream's ID header.
- The decoder reads SILK, hybrid and CELT packets of every frame size and applies
  the head's gain. Inband FEC is skipped.
- Channel mapping families 0, 1 and 255 decode; others are `ErrUnsupportedMapping`.

## Other decoders

| Package | Decodes |
| --- | --- |
| `media/alac` | Apple Lossless |
| `media/lpcm` | Uncompressed sound |
| `media/mpeg2` | MPEG-1 and MPEG-2 video |
| `media/mjpeg`, `media/dv`, `media/prores` | Motion JPEG, DV and Apple ProRes |
| `media/theora`, `media/vc1`, `media/vp6`, `media/screenvideo` | Theora, VC-1, VP6 and Flash Screen Video |

## audiomix

`audiomix.Mixer` sums sources of interleaved 16-bit PCM with clipping.

```go
mixer := audiomix.New(2, 2, 4800)
mixer.Push(0, microphone)
mixer.Push(1, desktop)
frame := make([]int16, 960*2)
mixer.Mix(frame)
```

| Call | Does |
| --- | --- |
| `New(sources, channels, backlog)` | Creates a mixer |
| `Push` | Queues a source's little-endian samples; one more than `backlog` frames ahead loses its oldest |
| `Mix` | Fills a frame from every source, padding missing samples with silence |

## v4l2

`v4l2` streams a V4L2 capture node with mmap buffers.

```go
camera, err := v4l2.Open("/dev/video0", image.Pt(1280, 720), 30)
if err != nil {
	return err
}

defer camera.Close()
for picture := range camera.Frames() {
	show(picture)
	camera.Recycle(picture)
}
return camera.Err()
```

| Call | Does |
| --- | --- |
| `Open(device, frame, maxFPS)` | Asks for YUYV, else MJPEG, near the frame's width and at least `MinWidth` (640) |
| `Frames` | Delivers `*image.RGBA` pictures letterboxed to the frame's aspect |
| `Recycle` | Returns a picture for reuse |
| `Err` | Why the stream ended |
| `Format` | The negotiated format |
| `CaptureCard` | A node's card name, if it captures video |
