package main

import (
	tea "charm.land/bubbletea/v2"
	lip "charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"unicode"
)

func color(hex string) lip.Style { return lip.NewStyle().Foreground(lip.Color(hex)) }

var mint = color("#68E3C4").Bold(true)
var muted = color("#8999B2")
var gold = color("#FFBE75")
var selected = color("#101B2C").Background(lip.Color("#89E8D5")).Bold(true)
var tabs = []string{"Tracks", "Artists", "Albums", "Playlists", "Favorites", "Queue"}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(clean(s), w, "…")
	return s + strings.Repeat(" ", max(0, w-lip.Width(s)))
}
func clock(v float64) string { n := max(0, int(v)); return fmt.Sprintf("%d:%02d", n/60, n%60) }
func (m *model) page() int {
	if m.sidebarWidth() > 0 {
		return m.h - 12
	}
	return max(0, m.h-12-m.panelHeight())
}
func (m *model) View() tea.View {
	var lines []string
	var images []tea.Image
	w := max(1, m.w-4)
	add := func(s string) { lines = append(lines, "  "+ansi.Truncate(s, w, "…")) }
	brand := mint.Render("tmus")
	status := m.note
	switch {
	case m.busy != "":
		status = m.busy
	case m.opening != "":
		status = "Opening playlist…"
	case len(m.pendingStars) > 0:
		status = "Updating favorites…"
	case m.loading:
		status = "Loading library…"
	}
	switch {
	case w < 32 || m.h < 13:
		add("Enlarge terminal · Ctrl+C exits")
	case m.audio == nil:
		for range max(1, (m.h-13)/2) {
			add("")
		}
		add(brand + "   " + muted.Render("JELLYFIN  /  SIGN IN"))
		add("")
		for j, label := range []string{"Server", "Username", "Password"} {
			prefix := muted.Render(fit(label, 11))
			if j == m.focus {
				prefix = mint.Render(fit("› "+label, 11))
			}
			add(prefix + m.inputs[j].View())
			add("")
		}
		check := "○"
		if m.remember {
			check = "●"
		}
		add(mint.Render(check+" Remember session") + "  " + muted.Render("Ctrl+R"))
		add("")
		if m.confirm {
			add(gold.Render("HTTP exposes login. Allow? [y/N]"))
		} else {
			add(gold.Render(clean(status)))
		}
		add(muted.Render("Tab  move    Enter  continue    Esc  quit"))
	case m.help:
		if m.h >= 15 {
			add("")
		}
		add(brand + "    KEYBOARD")
		add("")
		for _, s := range []string{"1–6 / h l   Switch sections", "j k / ↑ ↓   Navigate    g G  First / last", "Enter       Play / open    Esc  Back", "/           Search    R  Refresh", "f           Toggle favorite", "Shift+↑ ↓   Scroll untimed lyrics", "a / d       Queue / remove from queue", "Space       Pause    n p  Next / previous", fmt.Sprintf("[ ]         Seek %ds    + -  Volume", m.prefs.Seek), "r           Repeat track    q  Quit"} {
			add(s)
		}
		add("")
		add(mint.Render("Press any key to return"))
	default:
		extra := fmt.Sprintf("Vol %d%%", m.volume)
		if m.repeat {
			extra = "↻ 1   " + extra
		}
		add("")
		add(brand + muted.Render(fit("   "+m.s.Name, w-lip.Width(brand)-lip.Width(extra))) + mint.Render(extra))
		add("")
		var bar []string
		for j, t := range tabs {
			label := fmt.Sprintf(" %d %s ", j+1, t)
			if w < 70 && j != m.tab {
				label = fmt.Sprintf(" %d ", j+1)
			}
			if j == m.tab {
				label = selected.Render(label)
			} else {
				label = muted.Render(label)
			}
			bar = append(bar, label)
		}
		add(strings.Join(bar, ""))
		fullWidth := w
		side := m.sidebarWidth()
		header := len(lines)
		if side > 0 {
			w -= side + 3
		}
		title := tabs[m.tab]
		if m.title != "" {
			title += "  /  " + m.title
		}
		count := fmt.Sprintf("%d of %d", min(m.pos+1, len(m.rows)), len(m.rows))
		if m.search {
			add(mint.Render("/ ") + m.inputs[3].View())
		} else {
			if q := m.inputs[3].Value(); q != "" {
				title += "   / " + q
			}
			add(mint.Render(fit(title, w-len(count))) + muted.Render(count))
		}
		add(muted.Render(strings.Repeat("─", w)))
		if h := m.panelHeight(); h > 0 && side == 0 {
			images = m.panel(w, h, len(lines), add)
		}
		start := max(0, min(m.pos-m.page()/2, len(m.rows)-m.page()))
		for j := range m.page() {
			idx := start + j
			if idx >= len(m.rows) {
				if idx == 0 && !m.loading {
					add(muted.Render("  No items here"))
				} else {
					add("")
				}
				continue
			}
			r := m.rows[idx]
			marker := "  "
			if r.UserData.IsFavorite {
				marker = "♥ "
			}
			if r.ID != "" && r.ID == m.current.ID {
				marker = "▶ "
			}
			line := marker
			if r.children != nil {
				tail := fmt.Sprintf("%d tracks ›", len(r.children))
				name := r.Name
				if r.AlbumArtist != "" {
					name += "  ·  " + r.AlbumArtist
				}
				line += fit(name, w-3-lip.Width(tail)) + tail
			} else if m.tab == 3 && m.title == "" {
				line += fit(r.Name, w-5) + " ›"
			} else {
				size := w - 11
				if w >= 68 {
					line += fit(r.Name, size*4/10) + " " + fit(r.artist(), size*3/10) + " " + fit(r.Album, size-size*4/10-size*3/10-2)
				} else {
					line += fit(r.Name+"  ·  "+r.artist(), size)
				}
				line += fmt.Sprintf(" %7s", clock(float64(r.RunTimeTicks)/1e7))
			}
			if idx == m.pos {
				add(selected.Render(" " + line))
			} else {
				add(" " + line)
			}
		}
		add(muted.Render(strings.Repeat("─", w)))
		if side > 0 {
			body, art := m.sidebar(side, m.page(), w+5, header+2)
			images = art
			right := append([]string{mint.Render("NOW PLAYING"), muted.Render(strings.Repeat("─", side))}, body...)
			for j, r := range right {
				left := lines[header+j]
				sep := " │ "
				if j == 1 {
					sep = "─┼─"
				}
				lines[header+j] = left + strings.Repeat(" ", max(0, w+2-lip.Width(left))) + muted.Render(sep) + r
			}
			w = fullWidth
		}
		if m.current.ID == "" {
			add(muted.Render("  Select a track and press Enter"))
			add("")
		} else {
			state := m.state
			if m.paused {
				state = "Paused"
			}
			if side == 0 {
				add(mint.Render(state+"  ") + clean(m.current.Name) + "  " + muted.Render(clean(m.current.artist())))
			}
			left, right := clock(m.elapsed), clock(m.duration)
			prefix := ""
			if side > 0 {
				prefix = mint.Render(state + "  ")
			}
			size := max(1, w-len(left)-len(right)-4-lip.Width(prefix))
			filled := int(float64(size) * max(0, min(1, m.elapsed/max(1, m.duration))))
			add(prefix + left + "  " + mint.Render(strings.Repeat("━", filled)) + muted.Render(strings.Repeat("─", size-filled)) + "  " + right)
		}
		add(gold.Render(clean(status)))
		add(muted.Render(m.hints()))
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	// Some terminals erase graphics across an entire row when adjacent
	// text changes. Invalidate only when the rows sharing the cover change.
	for i, art := range images {
		neighbors := lines[art.Y : art.Y+art.Height]
		images[i].Key = fmt.Sprintf("%p:%d:%d:%s", art.Image, art.X, art.Y, strings.Join(neighbors, "\n"))
	}
	v.Images = images
	v.AltScreen = true
	return v
}

func (m *model) hints() string {
	if m.search {
		return "Enter Apply   Esc Clear"
	}
	var hints []string
	switch {
	case len(m.rows) == 0:
		if m.tab == 5 {
			hints = append(hints, "a Queue from tracks")
		} else {
			hints = append(hints, "R Refresh")
		}
	case m.title == "" && m.tab >= 1 && m.tab <= 3:
		hints = append(hints, "Enter Open")
	case m.tab == 5:
		hints = append(hints, "Enter Play", "d Remove", "f Favorite")
	default:
		hints = append(hints, "Enter Play", "a Queue", "f Favorite")
	}
	if m.inputs[3].Value() != "" {
		hints = append(hints, "Esc Clear")
	} else if m.title != "" {
		hints = append(hints, "Esc Back")
	}
	hints = append(hints, "/ Search")
	if m.current.ID != "" {
		if m.paused {
			hints = append(hints, "Space Resume")
		} else {
			hints = append(hints, "Space Pause")
		}
	}
	return strings.Join(append(hints, "? Help", "q Quit"), "   ")
}
