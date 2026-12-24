package main

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func TestNavigationDuringRequests(t *testing.T) {
	m := &model{audio: &audio{}, tab: 1, songs: []item{{ID: "1", Name: "One", Artists: []string{"Artist A"}}, {ID: "2", Name: "Two", Artists: []string{"Artist B"}}}, lists: []item{{ID: "p", Name: "Mix"}}}
	m.inputs[3] = textinput.New()
	m.inputs[3].SetValue("Artist")
	m.rebuild()
	press := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	hint := func(s string) {
		t.Helper()
		if !strings.Contains(m.hints(), s) {
			t.Fatal(m.hints())
		}
	}
	m.load(item{})
	press(tea.KeyDown)
	hint("Enter Open")
	press(tea.KeyEnter)
	hint("Esc Back")
	m.finish(result{action: "library", songs: m.songs, lists: m.lists})
	if m.title != "Artist B" {
		t.Fatal(m.title)
	}
	press(tea.KeyEscape)
	if m.pos != 1 || m.inputs[3].Value() != "Artist" {
		t.Fatal("lost selection or filter")
	}
	hint("Esc Clear")
	press('4')
	press(tea.KeyEnter)
	pending := result{action: "playlist", target: m.lists[0], seq: m.playlistSeq, songs: m.songs}
	press('1')
	m.finish(pending)
	if m.title != "" || m.tab != 0 {
		t.Fatal("late playlist hijacked navigation")
	}
	m.favorite(m.songs[0])
	press('a')
	press('6')
	hint("d Remove")
	press('/')
	hint("Enter Apply")
	press(tea.KeyEscape)
	m.finish(result{action: "favorite", target: m.songs[0]})
	if m.tab != 5 || len(m.queue) != 1 {
		t.Fatal("lost queue")
	}
}
