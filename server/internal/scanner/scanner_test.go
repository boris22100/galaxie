package scanner

import (
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestParseAudioStreams(t *testing.T) {
	sr, bd := parseAudioStreams([]ffprobeStream{
		{CodecType: "video", BitsPerRaw: "8"},
		{CodecType: "audio", SampleFmt: "s32", SampleRate: "48000", BitsPerSample: 0, BitsPerRaw: "24"},
	})
	if sr != 48000 || bd != 24 {
		t.Fatalf("attendu 48000 Hz / 24-bit, obtenu %d Hz / %d-bit", sr, bd)
	}

	sr, bd = parseAudioStreams([]ffprobeStream{
		{CodecType: "audio", SampleFmt: "s16", SampleRate: "44100", BitsPerSample: 16},
	})
	if sr != 44100 || bd != 16 {
		t.Fatalf("attendu 44100 Hz / 16-bit, obtenu %d Hz / %d-bit", sr, bd)
	}
}

func TestParseDiscYearAndReplayGain(t *testing.T) {
	if d := parseDiscNumber("2/3"); d != 2 {
		t.Fatalf("attendu disc 2, obtenu %d", d)
	}
	if y := parseYear("1997-03-18"); y != 1997 {
		t.Fatalf("attendu année 1997, obtenu %d", y)
	}
	if y := parseYear("invalid"); y != 0 {
		t.Fatalf("attendu année 0, obtenu %d", y)
	}

	tg, ag := parseReplayGainPair(map[string]string{
		"replaygain_track_gain": "-6.45 dB",
		"replaygain_album_gain": "-5.10 dB",
	})
	if tg < -6.46 || tg > -6.44 || ag < -5.11 || ag > -5.09 {
		t.Fatalf("attendu track -6.45 / album -5.10, obtenu %f / %f", tg, ag)
	}

	tg2, ag2 := parseReplayGainPair(map[string]string{
		"r128_track_gain": "-512",
		"r128_album_gain": "-256",
	})
	if tg2 < -2.01 || tg2 > -1.99 || ag2 < -1.01 || ag2 > -0.99 {
		t.Fatalf("attendu R128 -2.0 / -1.0, obtenu %f / %f", tg2, ag2)
	}
}

func TestNormalizeAndMergeDuplicateAlbums(t *testing.T) {
	if normalizeMetaKey("L’École du micro d’argent") != normalizeMetaKey("L'école du micro d'argent") {
		t.Fatalf("les variantes d'apostrophe/casse devraient produire la même clé")
	}

	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	ar1, err := upsertArtist(conn, "IAM", "")
	if err != nil {
		t.Fatalf("upsertArtist 1: %v", err)
	}
	ar2, err := upsertArtist(conn, "iam", "")
	if err != nil {
		t.Fatalf("upsertArtist 2: %v", err)
	}
	if ar1 != ar2 {
		t.Fatalf("attendu même artistID (%d vs %d)", ar1, ar2)
	}

	al1, err := upsertAlbum(conn, ar1, "L’École du micro d’argent", "Hip Hop", "cover1")
	if err != nil {
		t.Fatalf("upsertAlbum 1: %v", err)
	}
	al2, err := upsertAlbum(conn, ar1, "L'école du micro d'argent", "Rap/Hip Hop", "")
	if err != nil {
		t.Fatalf("upsertAlbum 2: %v", err)
	}
	if al1 != al2 {
		t.Fatalf("attendu même albumID (%d vs %d)", al1, al2)
	}
}
