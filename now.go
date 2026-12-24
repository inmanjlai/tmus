package main

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	lip "charm.land/lipgloss/v2"
)

type lyric struct {
	Text  string
	Start *int64
}
type lyrics struct {
	Metadata struct{ Offset int64 }
	Lyrics   []lyric
}
type lyricMsg struct {
	id string
	lyrics
}
type coverMsg struct {
	id  string
	img image.Image
}
type details struct {
	id string
	lyrics
	cover  image.Image
	scroll int

	synced bool
}

func (s session) cover(id string) image.Image {
	if !validID.MatchString(id) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", s.Base+"/Items/"+id+"/Images/Primary?maxWidth=640&maxHeight=640&format=Jpg", nil)
	if err != nil {
		return nil
	}
	s.authorize(req)
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return img
}

// Load each resource independently. Late results from skipped tracks are ignored.
func (m *model) loadDetails() tea.Cmd {
	i, s := m.current, m.s
	if i.ID == m.info.id {
		return nil
	}
	m.info = details{id: i.ID}
	if i.ID == "" {
		return nil
	}
	prefs := m.prefs
	return tea.Batch(func() tea.Msg {
		if prefs.HideLyrics {
			return nil
		}
		var l lyrics
		if s.request("GET", "/Audio/"+i.ID+"/Lyrics", nil, &l) != nil {
			return nil
		}
		return lyricMsg{i.ID, l}
	}, func() tea.Msg {
		if prefs.HideArt {
			return nil
		}
		img := s.cover(i.AlbumID)
		if img == nil {
			img = s.cover(i.ID)
		}
		return coverMsg{i.ID, img}
	})
}
func (l lyrics) timed() bool {
	var prev int64
	for j, line := range l.Lyrics {
		if line.Start == nil || j > 0 && *line.Start < prev {
			return false
		}
		prev = *line.Start
	}
	return len(l.Lyrics) == 1 || prev > 0
}
func (l details) active(seconds float64) int {
	if !l.synced {
		return -1
	}
	now := int64(seconds*1e7) + l.Metadata.Offset
	return sort.Search(len(l.Lyrics), func(i int) bool { return *l.Lyrics[i].Start > now }) - 1
}
func (m *model) panelHeight() int {
	if m.current.ID == "" || m.info.id != m.current.ID {
		return 0
	}
	if m.h < 18 || m.info.cover == nil && len(m.info.Lyrics) == 0 {
		return 0
	}
	return min(7, (m.h-12)/2)
}

func (m *model) panel(w, h, y int, add func(string)) []tea.Image {
	d := m.info
	var images []tea.Image
	prefix := ""
	if d.cover != nil {
		n := min(h, 24, (w-22)/2)
		if len(d.Lyrics) == 0 {
			n = min(h, 24, w/2)
		}
		images = []tea.Image{{Image: d.cover, X: 2, Y: y + (h-n)/2, Width: 2 * n, Height: n}}
		prefix = strings.Repeat(" ", 2*n+2)
		w -= len(prefix)
	}
	active := d.active(m.elapsed)
	start := max(0, active-h/2)
	if !d.synced {
		start = min(d.scroll, max(0, len(d.Lyrics)-h))
	}
	for j := range h {
		i := start + j
		text := ""
		if i < len(d.Lyrics) {
			line := fit(d.Lyrics[i].Text, w-2)
			switch {
			case i == active:
				text = mint.Render("  " + line)
			case !d.synced:
				text = "  " + line
			default:
				text = muted.Render("  " + line)
			}
		} else if len(d.Lyrics) == 0 && w > 0 {
			switch j - h/2 {
			case -1:
				text = mint.Render(clean(m.current.Name))
			case 0:
				text = clean(m.current.Album)
			case 1:
				text = muted.Render("No lyrics available")
			}
		}
		add(prefix + text)
	}
	return images
}

// Leave enough room for the track name, artist and duration.
func (m *model) sidebarWidth() int {
	if m.w < 72 || m.panelHeight() == 0 {
		return 0
	}
	return min(58, (m.w-4)*2/5)
}

func centered(s string, w int) string {
	s = strings.TrimSpace(fit(s, w))
	if s == "" {
		return ""
	}
	return strings.Repeat(" ", max(0, (w-lip.Width(s))/2)) + s
}

func (m *model) lyricTop(w, h int) int {
	top := 0
	if m.info.cover != nil {
		top = min(w/2, max(1, h-7), h*3/5)
		if h-top >= 9 {
			top++
		}
	}
	for _, field := range []string{m.current.Name, m.current.artist(), m.current.Album} {
		if strings.TrimSpace(field) != "" {
			top++
		}
	}
	if h-top >= 7 {
		top++
	}
	return top + 1
}

func (m *model) sidebar(w, h, x, y int) ([]string, []tea.Image) {
	rows := make([]string, h)
	var images []tea.Image
	top := 0
	hasLyrics := len(m.info.Lyrics) > 0
	if m.info.cover != nil {
		// Reserve three metadata lines, a divider and at least three lyric lines.
		n := min(w/2, h-3)
		if hasLyrics {
			n = min(n, max(1, h-7), h*3/5)
		}
		if n > 0 {
			images = []tea.Image{{Image: m.info.cover, X: x, Y: y, Width: w, Height: n}}
			top = n
			if h-top >= 9 || !hasLyrics && h-top > 3 {
				top++
			}
		}
	}
	for _, line := range []string{mint.Render(centered(m.current.Name, w)), centered(m.current.artist(), w), muted.Render(centered(m.current.Album, w))} {
		if line != "" {
			rows[top] = line
			top++
		}
	}
	if !hasLyrics {
		return rows, images
	}
	top = m.lyricTop(w, h) - 1
	left := (w - 8) / 2
	rows[top] = muted.Render(strings.Repeat("─", left) + " Lyrics " + strings.Repeat("─", w-left-8))
	top++
	active := m.info.active(m.elapsed)
	start := max(0, min(active-(h-top)/2, len(m.info.Lyrics)-(h-top)))
	if !m.info.synced {
		start = min(m.info.scroll, max(0, len(m.info.Lyrics)-(h-top)))
	}
	for j := top; j < h; j++ {
		i := start + j - top
		if i >= len(m.info.Lyrics) {
			break
		}
		line := m.info.Lyrics[i].Text
		if i == active {
			rows[j] = mint.Render(centered(line, w))
		} else {
			rows[j] = muted.Render(centered(line, w))
		}
	}
	return rows, images
}
