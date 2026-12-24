package main

import (
	"bytes"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLibrary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/music/Users/AuthenticateByName" {
			if r.Method != "POST" {
				t.Error(r.Method)
			}
			fmt.Fprint(w, `{"User":{"Id":"u"},"AccessToken":"abc"}`)
			return
		}
		if !strings.Contains(r.Header.Get("Authorization"), `Token="abc"`) {
			t.Error("missing auth")
		}
		switch r.URL.Path {
		case "/music/Items":
			if r.URL.Query().Get("StartIndex") == "0" {
				fmt.Fprint(w, `{"Items":[{"Id":"1","Name":"One","Artists":["A","B"],"Album":"First"}],"TotalRecordCount":2}`)
			} else {
				fmt.Fprint(w, `{"Items":[{"Id":"2","Name":"Two","Artists":["B"],"Album":"First"}],"TotalRecordCount":2}`)
			}
		case "/music/Playlists/p/Items":
			fmt.Fprint(w, `{"Items":[{"Id":"1","Type":"Audio"},{"Id":"3","Type":"Video"}]}`)
		case "/music/Users/u/FavoriteItems/1":
			if r.Method != "POST" {
				t.Error(r.Method)
			}
		case "/music/Sessions/Logout":
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	s := session{Base: srv.URL + "/music", Name: "test"}
	if err := s.login("test"); err != nil {
		t.Fatal(err)
	}
	songs, e := s.items("Audio", "")
	if e != nil || len(songs) != 2 {
		t.Fatal(songs, e)
	}
	list, e := s.items("Audio", "p")
	if e != nil || len(list) != 1 {
		t.Fatal(list, e)
	}
	m := &model{s: s, songs: songs, tab: 1, w: 80, h: 24, audio: &audio{}}
	m.inputs[3] = textinput.New()
	m.rebuild()
	if len(m.rows) != 2 || len(m.rows[1].children) != 2 {
		t.Fatal(m.rows)
	}
	press := func(k rune) { m.Update(tea.KeyPressMsg{Code: k, Text: string(k)}) }
	press('1')
	press('a')
	press('j')
	press('a')
	press('6')
	m.inputs[3].SetValue("two")
	m.rebuild()
	press('d')
	if len(m.queue) != 1 || m.queue[0].Name != "One" {
		t.Fatal(m.queue)
	}
	m.finish(m.favorite(songs[0])().(result))
	press('5')
	if len(m.rows) != 1 || !m.queue[0].UserData.IsFavorite {
		t.Fatal(m.rows)
	}
	for _, w := range []int{36, 60, 80, 140} {
		m.w = w
		for _, line := range strings.Split(m.View().Content, "\n") {
			if lipgloss.Width(line) > w {
				t.Fatal(line)
			}
		}
	}
	if err := s.logout(); err != nil {
		t.Fatal(err)
	}
}

func TestPlayback(t *testing.T) {
	// One second of silent unsigned PCM, served with HTTP range support.
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(8036))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, []uint32{16, 65537, 8000, 8000, 524289})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(8000))
	b.Write(bytes.Repeat([]byte{128}, 8000))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), `Token="abc"`) || r.URL.RawQuery != "Static=true" {
			t.Error("stream authentication")
		}
		w.Header().Set("Content-Type", "audio/wav")
		http.ServeContent(w, r, "test.wav", time.Time{}, bytes.NewReader(b.Bytes()))
	}))
	defer srv.Close()
	a, e := newAudio(session{Base: srv.URL, Token: "abc"}, "null")
	if e != nil {
		t.Fatal(e)
	}
	defer a.close()
	m := model{audio: a, order: []item{{ID: "first"}, {ID: "second"}}, queue: []item{{ID: "queued"}}}
	m.play(m.order[0])
	seen := map[string]bool{}
	for until := time.Now().Add(7 * time.Second); time.Now().Before(until); {
		m.poll()
		if m.state == "Playing" {
			seen[m.current.ID] = true
		}
		if m.state == "Finished" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(seen) != 3 || m.state != "Finished" {
		t.Fatal(seen, m.state)
	}
}
