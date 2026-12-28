package watch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxEpisodeFiles = 20
	maxEpisodeBytes = 50 << 20 // 50 MiB for episode JSON + HTML, as a safety cap
)

// episodeFileMu serialises writers/deleters of episode files. The tray is
// single-threaded for UI actions, but package-level helpers can also be used
// by tests or future callers; a concurrent save + delete must not observe a
// half-written episode.
var episodeFileMu sync.Mutex

// DefaultDir returns %LOCALAPPDATA%\Diagnorium\Watch\Episodes on Windows
// (os.UserCacheDir is %LocalAppData% there). On other systems it is the
// platform user cache directory, which is useful for local tests/dev.
func DefaultDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Diagnorium", "Watch", "Episodes")
}

func newEpisodeID(t time.Time) string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "watch-" + t.UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("watch-%s-%d", t.UTC().Format("20060102-150405"), t.UnixNano()%1000000)
}

// SaveEpisode writes <id>.json and <id>.html atomically under dir and returns
// both paths. Only watch-* episode files are ever pruned; other files in the
// directory are left alone. HTML is rendered from the same Episode as JSON.
func SaveEpisode(dir string, ep Episode) (jsonPath, htmlPath string, err error) {
	episodeFileMu.Lock()
	defer episodeFileMu.Unlock()
	if dir == "" {
		dir = DefaultDir()
	}
	if ep.ID == "" {
		ep.ID = newEpisodeID(ep.TriggeredAt)
	}
	if strings.ContainsAny(ep.ID, `/\`) || ep.ID == "." || ep.ID == ".." {
		return "", "", fmt.Errorf("watch: invalid episode id")
	}
	html, err := RenderHTML(ep)
	if err != nil {
		return "", "", err
	}
	data, err := json.MarshalIndent(ep, "", "  ")
	if err != nil {
		return "", "", err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	jsonPath = filepath.Join(dir, ep.ID+".json")
	htmlPath = filepath.Join(dir, ep.ID+".html")
	if err := writeFileAtomic(jsonPath, data, 0o600); err != nil {
		return "", "", err
	}
	if err := writeFileAtomic(htmlPath, html, 0o600); err != nil {
		return "", "", err
	}
	_ = pruneEpisodes(dir)
	return jsonPath, htmlPath, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".watch-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type episodeFile struct {
	path string
	when time.Time
	size int64
}

// pruneEpisodes keeps at most maxEpisodeFiles episodes and at most
// maxEpisodeBytes of watch-* files, removing the oldest episodes first.
// It never touches files that are not watch-*.json / watch-*.html.
func pruneEpisodes(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	episodes := map[string]*episodeFile{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "watch-") {
			continue
		}
		switch filepath.Ext(name) {
		case ".json", ".html":
		default:
			continue
		}
		id := strings.TrimSuffix(name, filepath.Ext(name))
		info, err := e.Info()
		if err != nil {
			continue
		}
		ep := episodes[id]
		if ep == nil {
			ep = &episodeFile{when: info.ModTime()}
			episodes[id] = ep
		}
		ep.size += info.Size()
	}
	list := make([]struct {
		id string
		*episodeFile
	}, 0, len(episodes))
	for id, ep := range episodes {
		list = append(list, struct {
			id string
			*episodeFile
		}{id, ep})
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].when.Equal(list[j].when) {
			return list[i].when.Before(list[j].when)
		}
		return list[i].id < list[j].id
	})
	var total int64
	for _, ep := range list {
		total += ep.size
	}
	for len(list) > maxEpisodeFiles || total > maxEpisodeBytes {
		if len(list) == 0 {
			break
		}
		old := list[0]
		list = list[1:]
		total -= old.size
		for _, ext := range []string{".json", ".html"} {
			_ = os.Remove(filepath.Join(dir, old.id+ext))
		}
	}
	return nil
}

// DeleteEpisodes removes only watch-*.json and watch-*.html files in dir.
// Returns the number of removed files.
func DeleteEpisodes(dir string) (int, error) {
	episodeFileMu.Lock()
	defer episodeFileMu.Unlock()
	if dir == "" {
		dir = DefaultDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "watch-") {
			continue
		}
		ext := filepath.Ext(e.Name())
		if ext != ".json" && ext != ".html" {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err == nil {
			removed++
		}
	}
	return removed, nil
}

// LatestReport returns the newest watch-*.html in dir, or "" if none exists.
func LatestReport(dir string) string {
	episodeFileMu.Lock()
	defer episodeFileMu.Unlock()
	if dir == "" {
		dir = DefaultDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var newest string
	var newestTime time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "watch-") || filepath.Ext(e.Name()) != ".html" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestTime) {
			newest = filepath.Join(dir, e.Name())
			newestTime = info.ModTime()
		}
	}
	return newest
}

// LoadEpisode reads one saved watch-*.json episode from dir and returns it
// together with its path. It never modifies the file; the JSON schema is the
// same Episode that Monitor saved.
func LoadEpisode(dir, id string) (Episode, string, error) {
	var ep Episode
	episodeFileMu.Lock()
	defer episodeFileMu.Unlock()
	if dir == "" {
		dir = DefaultDir()
	}
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\`) || id == "." || id == ".." {
		return ep, "", fmt.Errorf("watch: invalid episode id")
	}
	path := filepath.Join(dir, id+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		return ep, path, err
	}
	if err := json.Unmarshal(data, &ep); err != nil {
		return Episode{}, path, err
	}
	if ep.ID == "" {
		ep.ID = id
	}
	return ep, path, nil
}

// LatestEpisode returns the newest readable watch-*.json in dir and its path.
// Corrupt or unreadable files are skipped so a damaged episode cannot hide a
// valid one; when none exists the error is os.ErrNotExist-like.
func LatestEpisode(dir string) (Episode, string, error) {
	episodeFileMu.Lock()
	defer episodeFileMu.Unlock()
	if dir == "" {
		dir = DefaultDir()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Episode{}, "", err
	}
	type candidate struct {
		id   string
		when time.Time
	}
	var list []candidate
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "watch-") || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, candidate{id: strings.TrimSuffix(e.Name(), ".json"), when: info.ModTime()})
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].when.Equal(list[j].when) {
			return list[i].when.After(list[j].when)
		}
		return list[i].id > list[j].id
	})
	var lastErr error
	for _, c := range list {
		path := filepath.Join(dir, c.id+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			lastErr = err
			continue
		}
		var ep Episode
		if err := json.Unmarshal(data, &ep); err != nil {
			lastErr = err
			continue
		}
		if ep.ID == "" {
			ep.ID = c.id
		}
		return ep, path, nil
	}
	if lastErr != nil {
		return Episode{}, "", lastErr
	}
	return Episode{}, "", os.ErrNotExist
}
