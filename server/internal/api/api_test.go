package api

import (
	"testing"

	"github.com/boris22100/galaxie/internal/db"
)

func TestTrackSelectAndScanTracks(t *testing.T) {
	conn, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	res, err := conn.Exec(`INSERT INTO artists (name, sort_name) VALUES ('Limp Bizkit', 'limp bizkit')`)
	if err != nil {
		t.Fatalf("insert artist: %v", err)
	}
	arID, _ := res.LastInsertId()

	res, err = conn.Exec(`INSERT INTO albums (artist_id, title, genre) VALUES (?, 'Test Album', 'Rock')`, arID)
	if err != nil {
		t.Fatalf("insert album: %v", err)
	}
	alID, _ := res.LastInsertId()

	_, err = conn.Exec(`
		INSERT INTO tracks (album_id, artist_id, title, track_num, disc_num, duration_ms, file_path, file_size, file_mtime, format, sample_rate, bit_depth, replaygain_db)
		VALUES (?, ?, 'Track 1', 1, 2, 210000, '/music/test.flac', 1000, 1000, 'flac', 48000, 24, -6.25)
	`, alID, arID)
	if err != nil {
		t.Fatalf("insert track: %v", err)
	}

	rows, err := conn.Query(trackSelectForUser+` WHERE t.album_id = ?`, 1, 1, alID)
	if err != nil {
		t.Fatalf("query trackSelectForUser: %v", err)
	}
	defer rows.Close()

	tracks := scanTracks(rows)
	if len(tracks) != 1 {
		t.Fatalf("attendu 1 piste, obtenu %d", len(tracks))
	}
	if tracks[0].DiscNum != 2 || tracks[0].ReplayGainDb != -6.25 || tracks[0].BitDepth != 24 {
		t.Fatalf("métadonnées inattendues : %+v", tracks[0])
	}
}
