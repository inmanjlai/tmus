package main

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

func main() {
	base := flag.String("server", os.Getenv("TMUS_SERVER"), "Jellyfin base URL")
	user := flag.String("user", os.Getenv("TMUS_USER"), "username")
	remember := flag.Bool("remember", false, "save session in the desktop keyring")
	logout := flag.Bool("logout", false, "remove saved session")
	showPath := flag.Bool("config-path", false, "create config if missing and print its location")
	flag.Parse()
	dir, dirErr := os.UserConfigDir()
	if dirErr != nil {
		fmt.Fprintln(os.Stderr, dirErr)
		os.Exit(1)
	}
	path := filepath.Join(dir, "tmus", "config.json")
	var prefs preferences
	if !*logout {
		var configErr error
		prefs, configErr = loadConfig(path)
		if configErr != nil {
			fmt.Fprintln(os.Stderr, path, configErr)
			os.Exit(1)
		}
		if *showPath {
			fmt.Println(path)
			return
		}
	}
	saved, err := keyring("lookup", session{})
	if *logout {
		if err != nil {
			fmt.Println("No accessible saved session.")
			return
		}
		if saved.logout() != nil {
			fmt.Println("Could not confirm logout. Revoke the device in Jellyfin.")
		}
		if _, err = keyring("clear", session{}); err != nil {
			fmt.Fprintln(os.Stderr, "Failed to clear keyring")
			os.Exit(1)
		}
		fmt.Println("Saved session removed.")
		return
	}
	m := &model{remember: *remember, w: 80, h: 24, prefs: prefs, volume: prefs.Volume, repeat: prefs.Repeat, tab: slices.Index(tabs, prefs.Section)}
	*base = strings.TrimRight(strings.TrimSpace(*base), "/")
	if err == nil && (*base == "" || saved.Base == *base) && (*user == "" || saved.Name == *user) {
		m.restore = saved
		*base, *user = saved.Base, saved.Name
		m.remember = true
	}
	for i, p := range []string{"https://music.example.org", "Username", "Password", "Filter this view"} {
		t := textinput.New()
		t.Placeholder = p
		t.Prompt = ""
		t.SetWidth(36)
		m.inputs[i] = t
	}
	m.inputs[0].SetValue(*base)
	m.inputs[1].SetValue(*user)
	m.inputs[2].EchoMode = textinput.EchoPassword
	for m.focus < 2 && m.inputs[m.focus].Value() != "" {
		m.focus++
	}
	_, err = tea.NewProgram(m).Run()
	if m.audio != nil {
		m.audio.close()
		if e := m.savePreferences(path); e != nil {
			fmt.Fprintln(os.Stderr, "Could not save preferences", path, e)
		}
	}
	if m.s.Token != "" && !m.stored {
		m.s.logout()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type row struct {
	item
	children []item
	index    int
}
type model struct {
	returnPos                                               int
	returnQuery                                             string
	loading                                                 bool
	playlistSeq                                             int
	opening                                                 string
	pendingStars                                            map[string]bool
	refreshedStars                                          map[string]bool
	prefs                                                   preferences
	info                                                    details
	w, h, focus, tab, pos, volume                           int
	inputs                                                  [4]textinput.Model
	remember, stored, confirm, search, help, paused, repeat bool
	s, restore                                              session
	audio                                                   *audio
	busy, note, title, state                                string
	songs, lists, inside, queue, order                      []item
	rows                                                    []row
	current                                                 item
	index                                                   int
	elapsed, duration                                       float64
}
type result struct {
	seq          int
	listErr      error
	action       string
	s            session
	saved        bool
	songs, lists []item
	target       item
	err          error
}
type pulse time.Time

func tick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg { return pulse(t) })
}
func (m *model) Init() tea.Cmd {
	if m.restore.Token != "" {
		if strings.HasPrefix(m.restore.Base, "http://") {
			m.confirm = true
			return nil
		}
		return m.connect()
	}
	return m.inputs[m.focus].Focus()
}
func (m *model) connect() tea.Cmd {
	s := m.restore
	save := m.remember
	if s.Token == "" {
		s.Base = strings.TrimRight(strings.TrimSpace(m.inputs[0].Value()), "/")
		s.Name = m.inputs[1].Value()
	}
	if !validBase(s.Base) || s.Name == "" {
		m.note = "Enter a full server URL and username."
		return nil
	}
	pass := m.inputs[2].Value()
	m.inputs[2].Reset()
	m.busy = "Signing in…"
	return func() tea.Msg {
		r := result{action: "login", s: s}
		if s.Token != "" {
			r.err = s.request("GET", "/Users/Me", nil, nil)
			r.saved = true
		} else {
			r.err = r.s.login(pass)
			if r.err == nil && save {
				_, e := keyring("store", r.s)
				r.saved = e == nil
			}
		}
		return r
	}
}
func (m *model) load(target item) tea.Cmd {
	s := m.s
	if target.ID == "" {
		if m.loading {
			return nil
		}
		m.loading = true
		m.refreshedStars = make(map[string]bool)
	} else {
		m.playlistSeq++
		m.opening = target.ID
	}
	seq := m.playlistSeq
	return func() tea.Msg {
		r := result{action: "library", target: target, seq: seq}
		if target.ID != "" {
			r.action = "playlist"
			r.songs, r.err = s.items("Audio", target.ID)
		} else {
			r.songs, r.err = s.items("Audio", "")
			if r.err == nil {
				r.lists, r.listErr = s.items("Playlist", "")
			}
		}
		return r
	}
}
func (m *model) favorite(i item) tea.Cmd {
	s := m.s
	if m.pendingStars == nil {
		m.pendingStars = make(map[string]bool)
	}
	if m.pendingStars[i.ID] {
		return nil
	}
	m.pendingStars[i.ID] = true
	return func() tea.Msg {
		method := "POST"
		if i.UserData.IsFavorite {
			method = "DELETE"
		}
		i.UserData.IsFavorite = !i.UserData.IsFavorite
		return result{action: "favorite", target: i, err: s.request(method, "/Users/"+s.User+"/FavoriteItems/"+i.ID, nil, nil)}
	}
}
func (m *model) finish(r result) tea.Cmd {
	switch r.action {
	case "login":
		m.busy = ""
	case "library":
		m.loading = false
		for j, i := range r.songs {
			if star, ok := m.refreshedStars[i.ID]; ok {
				r.songs[j].UserData.IsFavorite = star
			}
		}
		m.refreshedStars = nil
	case "favorite":
		delete(m.pendingStars, r.target.ID)
	case "playlist":
		if r.seq != m.playlistSeq || m.opening != r.target.ID {
			return nil
		}
		m.opening = ""
		if m.tab != 3 || m.title != "" || m.search || len(m.rows) == 0 || m.rows[m.pos].ID != r.target.ID {
			return nil
		}
	}
	if r.err != nil {
		m.note = r.err.Error()
		if r.action == "login" {
			m.restore = session{}
			return m.inputs[m.focus].Focus()
		}
		return nil
	}
	switch r.action {
	case "login":
		m.s, m.stored = r.s, r.saved
		m.note = ""
		if m.remember && !m.stored {
			m.note = "Keyring unavailable · temporary session"
		}
		a, e := newAudio(m.s, "")
		if e != nil {
			m.note = e.Error()
			if !m.stored {
				m.s.logout()
			}
			m.s = session{}
			m.restore = session{}
			return m.inputs[m.focus].Focus()
		}
		m.audio = a
		a.send("set", "volume", fmt.Sprint(m.volume))
		return tea.Batch(tick(), m.load(item{}))
	case "library":
		m.songs = r.songs
		if r.listErr == nil {
			m.lists = r.lists
		} else {
			m.note = "Could not refresh playlists · R retry"
		}
		m.rebuild()
	case "playlist":
		m.open(r.target.Name, r.songs)
	case "favorite":
		if m.loading {
			m.refreshedStars[r.target.ID] = r.target.UserData.IsFavorite
		}
		for _, set := range [][]item{m.songs, m.inside, m.queue, m.order} {
			for j := range set {
				if set[j].ID == r.target.ID {
					set[j].UserData = r.target.UserData
				}
			}
		}
		if m.current.ID == r.target.ID {
			m.current.UserData = r.target.UserData
		}
		m.rebuild()
	}
	return nil
}
func (m *model) reset() {
	m.opening = ""
	m.title = ""
	m.inside = nil
	m.pos = 0
	m.inputs[3].Reset()
	m.rebuild()
}
func (m *model) open(title string, items []item) {
	m.returnPos, m.returnQuery = m.pos, m.inputs[3].Value()
	m.title = title
	m.inside = items
	m.pos = 0
	m.inputs[3].Reset()
	m.rebuild()
}
func (m *model) rebuild() {
	var rows []row
	tracks := m.songs
	switch {
	case m.title != "":
		tracks = m.inside
	case m.tab == 5:
		tracks = m.queue
	case m.tab == 3:
		tracks = m.lists
	case m.tab == 1 || m.tab == 2:
		groups := map[string]int{}
		for _, i := range tracks {
			names := i.Artists
			if len(names) == 0 {
				names = []string{i.artist()}
			}
			if m.tab == 2 {
				names = []string{i.Album}
				if i.Album == "" {
					names[0] = "Unknown album"
				}
			}
			for _, name := range names {
				key, by := name, ""
				if m.tab == 2 {
					by = i.AlbumArtist
					if by == "" {
						by = i.artist()
					}
					key = i.AlbumID
					if key == "" {
						key = by + "\x00" + name
					}
				}
				j, ok := groups[key]
				if !ok {
					j = len(rows)
					groups[key] = j
					rows = append(rows, row{item: item{Name: name, AlbumArtist: by}})
				}
				rows[j].children = append(rows[j].children, i)
			}
		}
		sort.SliceStable(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
		tracks = nil
	}
	for j, i := range tracks {
		if m.tab != 4 || i.UserData.IsFavorite {
			rows = append(rows, row{item: i, index: j})
		}
	}
	q := strings.ToLower(m.inputs[3].Value())
	m.rows = rows[:0]
	for _, r := range rows {
		if q == "" || strings.Contains(strings.ToLower(r.Name+" "+r.artist()+" "+r.Album), q) {
			m.rows = append(m.rows, r)
		}
	}
	m.pos = max(0, min(m.pos, len(m.rows)-1))
}
func (m *model) play(i item) {
	m.current = i
	m.elapsed = 0
	m.duration = float64(i.RunTimeTicks) / 1e7
	m.paused = false
	m.state = "Loading"
	if !m.audio.send("loadfile", m.audio.prefix+i.ID, "replace") {
		m.state = "Error"
	}
	m.audio.send("set", "pause", "no")
}
func (m *model) advance(step int) {
	if step > 0 && len(m.queue) > 0 {
		i := m.queue[0]
		m.queue = m.queue[1:]
		m.play(i)
		if m.tab == 5 {
			m.rebuild()
		}
		return
	}
	if m.current.ID == "" {
		return
	}
	if len(m.order) > 0 && m.index+step < len(m.order) {
		m.index = (m.index + step + len(m.order)) % len(m.order)
		m.play(m.order[m.index])
		return
	}
	m.audio.send("stop", "", "")
	m.current = item{}
	m.state = "Finished"
}
func (m *model) poll() {
	for {
		switch m.audio.poll() {
		case 0:
			if m.state == "Playing" {
				m.elapsed = m.audio.number("time-pos")
				if d := m.audio.number("duration"); d > 0 {
					m.duration = d
				}
			}
			return
		case 1:
			m.state = "Playing"
		case 2:
			if m.repeat {
				m.play(m.current)
			} else {
				m.advance(1)
			}
		case -1:
			m.state = "Playback error"
		}
	}
}
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = v.Width, v.Height
		for j := range m.inputs {
			m.inputs[j].SetWidth(max(5, min(54, m.w-20)))
		}
		return m, nil
	case result:
		return m, m.finish(v)
	case lyricMsg:
		if v.id == m.current.ID {
			m.info.lyrics = v.lyrics
			m.info.synced = v.lyrics.timed()
		}
		return m, nil
	case coverMsg:
		if v.id == m.current.ID {
			m.info.cover = v.img
		}
		return m, nil
	case pulse:
		m.poll()
		return m, tea.Batch(tick(), m.loadDetails())
	}
	key := ""
	if k, ok := msg.(tea.KeyPressMsg); ok {
		key = k.String()
		if k.Code == tea.KeySpace {
			key = "space"
		}
		if key == "ctrl+c" {
			return m, tea.Quit
		}
	}
	if m.busy != "" {
		return m, nil
	}
	if m.audio == nil {
		if m.confirm {
			if key == "y" {
				m.confirm = false
				return m, m.connect()
			}
			if key == "n" || key == "esc" || key == "enter" {
				m.confirm = false
				m.restore = session{}
				m.focus = 0
				return m, m.inputs[0].Focus()
			}
			return m, nil
		}
		switch key {
		case "esc":
			return m, tea.Quit
		case "ctrl+r":
			m.remember = !m.remember
			return m, nil
		case "enter":
			if m.focus == 2 {
				if strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.inputs[0].Value())), "http://") {
					m.confirm = true
					return m, nil
				}
				return m, m.connect()
			}
			fallthrough
		case "tab", "shift+tab", "up", "down":
			m.inputs[m.focus].Blur()
			if key == "shift+tab" || key == "up" {
				m.focus = (m.focus + 2) % 3
			} else {
				m.focus = (m.focus + 1) % 3
			}
			return m, m.inputs[m.focus].Focus()
		}
		var cmd tea.Cmd
		m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
		return m, cmd
	}
	if m.search {
		if key == "enter" || key == "esc" {
			m.search = false
			m.inputs[3].Blur()
			if key == "esc" {
				m.inputs[3].Reset()
				m.rebuild()
			}
			return m, nil
		}
		old := m.inputs[3].Value()
		var cmd tea.Cmd
		m.inputs[3], cmd = m.inputs[3].Update(msg)
		if old != m.inputs[3].Value() {
			m.pos = 0
			m.rebuild()
		}
		return m, cmd
	}
	if key == "" {
		return m, nil
	}
	if m.help {
		m.help = false
		return m, nil
	}
	m.note = ""
	switch key {
	case "shift+up", "shift+down":
		if !m.info.synced && m.panelHeight() > 0 {
			height := m.panelHeight()
			if w := m.sidebarWidth(); w > 0 {
				height = m.page() - m.lyricTop(w, m.page())
			}
			step := 1
			if key == "shift+up" {
				step = -1
			}
			m.info.scroll = max(0, min(m.info.scroll+step, len(m.info.Lyrics)-height))
		}
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
	case "/":
		m.opening = ""
		m.search = true
		return m, m.inputs[3].Focus()
	case "esc", "backspace":
		m.opening = ""
		if m.inputs[3].Value() != "" {
			m.inputs[3].Reset()
			m.rebuild()
		} else if m.title != "" {
			m.inside = nil
			m.title = ""
			m.pos = m.returnPos
			m.inputs[3].SetValue(m.returnQuery)
			m.rebuild()
		}
	case "1", "2", "3", "4", "5", "6":
		m.tab = int(key[0] - '1')
		m.reset()
	case "tab", "right", "l":
		m.tab = (m.tab + 1) % 6
		m.reset()
	case "shift+tab", "left", "h":
		m.tab = (m.tab + 5) % 6
		m.reset()
	case "j", "down":
		m.pos++
	case "k", "up":
		m.pos--
	case "pgdown":
		m.pos += m.page()
	case "pgup":
		m.pos -= m.page()
	case "g":
		m.pos = 0
	case "G":
		m.pos = len(m.rows) - 1
	case "R":
		return m, m.load(item{})
	case "r":
		m.repeat = !m.repeat
	case "n":
		m.advance(1)
	case "p":
		m.advance(-1)
	case "space":
		if m.current.ID != "" {
			m.paused = !m.paused
			v := "no"
			if m.paused {
				v = "yes"
			}
			m.audio.send("set", "pause", v)
		}
	case "[", "]":
		d := m.prefs.Seek
		if key == "[" {
			d = -d
		}
		m.audio.send("seek", fmt.Sprint(d), "relative")
	case "+", "=", "-":
		d := m.prefs.VolumeStep
		if key == "-" {
			d = -d
		}
		m.volume = max(0, min(100, m.volume+d))
		m.audio.send("set", "volume", fmt.Sprint(m.volume))
	case "enter", "a", "d", "f":
		if len(m.rows) == 0 {
			break
		}
		r := m.rows[m.pos]
		if r.children != nil {
			if key == "enter" {
				m.open(r.Name, r.children)
			}
			break
		}
		if m.tab == 3 && m.title == "" {
			if key == "enter" {
				return m, m.load(r.item)
			}
			break
		}
		switch key {
		case "f":
			return m, m.favorite(r.item)
		case "a":
			m.queue = append(m.queue, r.item)
			m.note = "Queued · " + r.Name
			if m.tab == 5 {
				m.rebuild()
			}
		case "d":
			if m.tab == 5 {
				m.queue = append(m.queue[:r.index], m.queue[r.index+1:]...)
				m.rebuild()
			}
		case "enter":
			if m.tab == 5 {
				m.queue = append(m.queue[:r.index], m.queue[r.index+1:]...)
				m.rebuild()
			} else {
				m.order = nil
				for _, v := range m.rows {
					m.order = append(m.order, v.item)
				}
				m.index = m.pos
			}
			m.play(r.item)
		}
	}
	m.pos = max(0, min(m.pos, len(m.rows)-1))
	if m.opening != "" && (len(m.rows) == 0 || m.rows[m.pos].ID != m.opening) {
		m.opening = ""
	}
	return m, nil
}
