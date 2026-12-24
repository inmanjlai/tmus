package main

import (
	tea "charm.land/bubbletea/v2"
	lip "charm.land/lipgloss/v2"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNowPlaying(t *testing.T) {
	zero := int64(0)
	if (lyrics{Lyrics: []lyric{{Start: &zero}, {Start: &zero}}}).timed() {
		t.Fatal("zero timestamps")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "test-token") {
			t.Error("missing authorization")
		}
		switch r.URL.Path {
		case "/Audio/song/Lyrics":
			w.Write([]byte(`{"Lyrics":[{"Text":"First","Start":10000000},{"Text":"Second","Start":30000000}]}`))
		case "/Items/album/Images/Primary":
			http.NotFound(w, r)
		case "/Items/song/Images/Primary":
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 8, 8)))
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	m := &model{w: 80, h: 24, audio: &audio{}, current: item{ID: "song", AlbumID: "album", Name: "Title", Artists: []string{"Singer"}, Album: "Record"}, s: session{Base: server.URL, Token: "test-token"}}
	for _, cmd := range m.loadDetails()().(tea.BatchMsg) {
		m.Update(cmd())
	}
	if m.info.cover == nil || m.info.active(0) != -1 || m.info.active(3) != 1 || m.info.active(1.5) != 0 {
		t.Fatal("art or timing")
	}
	m.elapsed = 3
	m.Update(lyricMsg{id: "previous"})
	m.Update(coverMsg{id: "previous"})
	for _, width := range []int{36, 71, 72, 80, 120, 180} {
		m.w = width

		view := m.View()
		v := view.Content
		if len(view.Images) != 1 {
			t.Fatal("missing cover")
		}
		art := view.Images[0]
		if art.X+art.Width > width-2 || art.Y+art.Height > m.h {
			t.Fatal(art)
		}
		if width >= 72 {
			if art.X != width-2-m.sidebarWidth() || art.Width != m.sidebarWidth() || art.Y != 6 {
				t.Fatal(art)
			}
			for _, label := range []string{"Title", "Singer", "Record", " Lyrics "} {
				if !strings.Contains(v, label) {
					t.Fatal(v)
				}
			}
			if m.page() != 12 {
				t.Fatal("sidebar reduced library height")
			}
			for _, line := range strings.Split(v, "\n") {
				if strings.Contains(line, "Second") {
					_, right, ok := strings.Cut(line, "│")
					if !ok || !strings.Contains(right, "Second") {
						t.Fatal(line)
					}
				}
			}
		}
		if strings.Contains(v, "› Second") || !strings.Contains(v, "Second") || lip.Width(v) > width || lip.Height(v) > m.h {
			t.Fatal(v)
		}
		m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
		if m.View().Content != v || strings.Contains(v, "y Expand") || strings.Contains(v, "y Lyrics/art") {
			t.Fatal("unexpected expanded view")
		}
	}
	m.Update(lyricMsg{"song", lyrics{Lyrics: make([]lyric, 40)}})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift})
	if m.info.scroll != 1 || m.info.active(5) != -1 {
		t.Fatal("untimed scroll")
	}
	m.current = item{ID: "next"}
	m.loadDetails()
	if m.info.cover != nil || len(m.info.Lyrics) > 0 {
		t.Fatal("stale details")
	}
}

func TestSidebarVariants(t *testing.T) {
	m := &model{w: 72, audio: &audio{}, current: item{ID: "song", Name: "Title", Album: "Record", Artists: []string{"Singer"}}}
	for _, height := range []int{18, 24, 42} {
		m.h = height
		for _, art := range []bool{false, true} {
			for _, words := range []bool{false, true} {
				m.info = details{id: "song"}
				if art {
					m.info.cover = image.NewRGBA(image.Rect(0, 0, 16, 16))
				}
				if words {
					m.info.Lyrics = []lyric{{Text: "Example line"}}
				}
				v := m.View()
				if (len(v.Images) > 0) != art || lip.Height(v.Content) > height || lip.Width(v.Content) > m.w {
					t.Fatal(height, art, words, v.Content)
				}
				if !art && !words {
					if m.sidebarWidth() != 0 {
						t.Fatal("unexpected sidebar")
					}
					continue
				}
				lines := strings.Split(v.Content, "\n")
				top := 6
				if art {
					top += v.Images[0].Height
				}
				body := strings.Join(lines[top:], "\n")
				if !strings.Contains(body, "Title") || !strings.Contains(body, "Singer") || !strings.Contains(body, "Record") || strings.Contains(body, "Example line") != words {
					t.Fatal(body)
				}
			}
		}
	}
}

func TestCoverRefreshOnAdjacentScroll(t *testing.T) {
	m := &model{w: 100, h: 24, audio: &audio{}, current: item{ID: "playing"}, rows: make([]row, 30)}
	m.info = details{id: "playing", cover: image.NewRGBA(image.Rect(0, 0, 16, 16))}
	for i := range m.rows {
		m.rows[i].Name = string(rune('A' + i))
	}
	key := func() string { return m.View().Images[0].Key }
	first := key()
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	second := key()
	if first == second {
		t.Fatal("selection change did not refresh cover")
	}
	m.elapsed = 13
	if key() != second {
		t.Fatal("playback tick invalidated cover")
	}
	m.pos = 12
	before := key()
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if key() == before {
		t.Fatal("scroll did not refresh cover")
	}
}

func TestHeaderSpacing(t *testing.T) {
	m := &model{w: 80, h: 24, audio: &audio{}}
	lines := strings.Split(m.View().Content, "\n")
	if strings.Contains(lines[1], "Queue") || strings.TrimSpace(lines[0]) != "" || !strings.HasPrefix(strings.TrimSpace(lines[1]), mint.Render("tmus")) || strings.TrimSpace(lines[2]) != "" {
		t.Fatal(lines[:3])
	}
}
