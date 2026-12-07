package scanner

import "testing"

func TestParseAudioStreams(t *testing.T) {
	// Cas réel FLAC 24-bit / 48 kHz où bits_per_sample vaut 0 et bits_per_raw_sample vaut "24"
	sr, bd := parseAudioStreams([]ffprobeStream{
		{CodecType: "video", BitsPerRaw: "8"},
		{CodecType: "audio", SampleFmt: "s32", SampleRate: "48000", BitsPerSample: 0, BitsPerRaw: "24"},
	})
	if sr != 48000 || bd != 24 {
		t.Fatalf("attendu 48000 Hz / 24-bit, obtenu %d Hz / %d-bit", sr, bd)
	}

	// Cas FLAC 16-bit / 44.1 kHz
	sr, bd = parseAudioStreams([]ffprobeStream{
		{CodecType: "audio", SampleFmt: "s16", SampleRate: "44100", BitsPerSample: 16},
	})
	if sr != 44100 || bd != 16 {
		t.Fatalf("attendu 44100 Hz / 16-bit, obtenu %d Hz / %d-bit", sr, bd)
	}
}
