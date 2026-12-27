/* Decodes a stream with libspeex the way speexdec does, but to the float32
 * samples speex_decode computes: the 80-byte header and then each packet with
 * its length in two little-endian bytes before it, from standard input to
 * standard output. SOURCE.txt says how it is built. */
#include <speex/speex.h>
#include <speex/speex_callbacks.h>
#include <speex/speex_header.h>
#include <speex/speex_stereo.h>
#include <stdio.h>
#include <string.h>

int main(void) {
	static char packet[65536];
	static float out[2 * 640];
	SpeexStereoState *stereo = speex_stereo_state_init();
	SpeexCallback callback = {SPEEX_INBAND_STEREO, speex_std_stereo_request_handler, stereo, 0, 0};
	SpeexBits bits;
	int size, channels, frames;
	unsigned char length[2];

	if (fread(packet, 1, 80, stdin) != 80)
		return 1;
	SpeexHeader *header = speex_packet_to_header(packet, 80);
	if (!header)
		return 1;
	void *decoder = speex_decoder_init(speex_lib_get_mode(header->mode));
	speex_decoder_ctl(decoder, SPEEX_GET_FRAME_SIZE, &size);
	channels = header->nb_channels;
	frames = header->frames_per_packet ? header->frames_per_packet : 1;
	if (channels == 2)
		speex_decoder_ctl(decoder, SPEEX_SET_HANDLER, &callback);
	speex_bits_init(&bits);
	while (fread(length, 1, 2, stdin) == 2) {
		int bytes = length[0] | length[1] << 8;
		if (fread(packet, 1, bytes, stdin) != bytes)
			return 1;
		speex_bits_read_from(&bits, packet, bytes);
		for (int i = 0; i < frames; i++) {
			/* A band that is silent leaves what the one above it is
			 * folded from as it finds it. */
			memset(out, 0, sizeof out);
			if (speex_decode(decoder, &bits, out) != 0 || speex_bits_remaining(&bits) < 0)
				break;
			if (channels == 2)
				speex_decode_stereo(out, size, stereo);
			fwrite(out, sizeof *out, size * channels, stdout);
		}
	}
	return 0;
}
