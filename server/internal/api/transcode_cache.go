package api

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var transcodePruneMu sync.Mutex

func transcodeCacheDir(dataDir string) string {
	return filepath.Join(dataDir, "cache", "transcode")
}

func transcodeCacheMaxBytes() int64 {
	mb := int64(2048)
	if raw := strings.TrimSpace(os.Getenv("GALAXIE_TRANSCODE_CACHE_MB")); raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v >= 0 {
			mb = v
		}
	}
	return mb * 1024 * 1024
}

func transcodeCachePath(dataDir string, trackID int64, bitrate string, modUnix int64) string {
	safeBitrate := strings.ReplaceAll(bitrate, "/", "")
	return filepath.Join(transcodeCacheDir(dataDir), fmt.Sprintf("%d_%s_%d.ogg", trackID, safeBitrate, modUnix))
}

func touchCacheFile(path string) {
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}

func pruneTranscodeCache(dataDir string, maxBytes int64) {
	if maxBytes <= 0 {
		return
	}
	transcodePruneMu.Lock()
	defer transcodePruneMu.Unlock()

	dir := transcodeCacheDir(dataDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	type cachedFile struct {
		path    string
		size    int64
		modTime time.Time
	}
	var files []cachedFile
	var total int64

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".ogg") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, cachedFile{
			path:    filepath.Join(dir, e.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		total += info.Size()
	}

	if total <= maxBytes {
		return
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})

	for _, f := range files {
		if total <= maxBytes {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}
