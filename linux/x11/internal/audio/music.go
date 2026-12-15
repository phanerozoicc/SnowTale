package audio

import (
	"os"
	"path/filepath"
	"time"
)

// The built-in tracks in their playlist order — the five Kevin MacLeod
// recordings of the macOS edition (assets/music/*.mp3, CC-BY 4.0). On
// Linux they ship as Opus transcodes in linux/music, the same files the
// GNOME Shell extension plays; the deb installs them into
// /usr/share/snowtale/audio.
var builtInTracks = []struct {
	file  string
	title string
}{
	{"We_Wish_You.opus", "We Wish You a Merry Christmas"},
	{"Jingle_Bells.opus", "Jingle Bells · 铃儿响叮当"},
	{"Deck_the_Halls_B.opus", "Deck the Halls · 装饰大厅"},
	{"Silent_Night.opus", "Silent Night · 平安夜"},
	{"Dance_Of_The_Sugar_Plum_Fairies.opus", "糖梅仙子舞曲"},
}

type musicTrack struct {
	path  string
	title string
}

// musicDirs are searched in order; the first directory that holds at
// least one track wins. The packaged path comes first, then two
// development layouts: the x11 tree inside the repository (repo/linux/
// music next to repo/linux/x11) and a bare checkout started in its root.
func musicDirs() []string {
	dirs := []string{"/usr/share/snowtale/audio"}
	if exe, err := os.Executable(); err == nil {
		exe, err = filepath.EvalSymlinks(exe)
		if err == nil {
			// <repo>/linux/x11/snowtale → <repo>/linux/music
			dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "music"))
			dirs = append(dirs, filepath.Join(filepath.Dir(exe), "music"))
		}
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "..", "music"))
		dirs = append(dirs, filepath.Join(wd, "music"))
	}
	return dirs
}

// scanTracks looks for the built-ins inside dir; missing tracks are
// skipped, the order of the rest is preserved.
func scanTracks(dir string) []musicTrack {
	var out []musicTrack
	for _, def := range builtInTracks {
		path := filepath.Join(dir, def.file)
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			out = append(out, musicTrack{path: path, title: def.title})
		}
	}
	return out
}

func (s *System) scanMusic(override string) {
	dirs := []string{override}
	if override == "" {
		dirs = musicDirs()
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if tracks := scanTracks(dir); len(tracks) > 0 {
			s.tracks = tracks
			s.musicDir = dir
			return
		}
	}
}

// stopMusicLocked kills the running track and forgets it. The watcher's
// Wait then returns, but the generation check keeps it from advancing the
// playlist.
func (s *System) stopMusicLocked() {
	if s.musicCmd == nil {
		return
	}
	s.musicGen++
	cmd := s.musicCmd
	s.musicCmd = nil
	go cmd.Kill()
}

// startMusic begins the current track and arms its watcher. The volume is
// passed to the player; pw-play and paplay both decode the Opus tracks and
// take a volume switch. musicBusy serializes startups: the frame loop's
// Update and the track-end watcher can both decide to start a track while
// the process spawn is still in flight, and without the flag both would.
func (s *System) startMusic() {
	s.mu.Lock()
	if s.closed || !s.musicWant || len(s.tracks) == 0 || s.musicCmd != nil || s.musicBusy {
		s.mu.Unlock()
		return
	}
	kind := s.player()
	if kind == playerNone {
		s.mu.Unlock()
		return
	}
	if !s.musicCapable(kind) {
		s.logf("音乐：%s 不能解码 Opus 曲目（需要 pw-play 或 paplay），只播放音效", kind)
		s.mu.Unlock()
		return
	}
	track := s.tracks[s.musicIdx%len(s.tracks)]
	volume := int(s.volume*100 + 0.5)
	s.musicVol = volume
	s.musicGen++
	gen := s.musicGen
	s.musicBusy = true
	args := append(volumeArgs(kind, s.volume), track.path)
	s.mu.Unlock()

	h, err := s.runner.start(kind.String(), args...)
	if err != nil {
		s.logf("音乐：%s 启动失败：%v", kind, err)
		s.mu.Lock()
		s.musicBusy = false
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.musicBusy = false
	if s.closed || !s.musicWant || s.musicGen != gen {
		// The configuration moved on while the process was starting.
		s.mu.Unlock()
		go h.Kill()
		return
	}
	s.musicCmd = h
	s.logf("音乐：播放 %s（%s）", track.title, kind)
	s.mu.Unlock()

	go s.watchMusic(h, gen)
}

// watchMusic waits for the track to end and advances the playlist. A kill
// caused by pause/reload shows up as a generation mismatch and is ignored.
func (s *System) watchMusic(h handle, gen int) {
	h.Wait()
	time.Sleep(150 * time.Millisecond) // small breath between tracks
	s.mu.Lock()
	if s.closed || !s.musicWant || s.musicGen != gen || s.musicCmd != h {
		s.mu.Unlock()
		return
	}
	s.musicCmd = nil
	s.musicIdx = (s.musicIdx + 1) % len(s.tracks)
	s.mu.Unlock()
	s.startMusic()
}
