package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type session struct{ Base, Name, Device, User, Token string }
type item struct {
	ID, Name, Type, Album, AlbumID, AlbumArtist string
	Artists                                     []string
	RunTimeTicks                                int64
	UserData                                    struct{ IsFavorite bool }
}

func (i item) artist() string {
	if len(i.Artists) > 0 {
		return strings.Join(i.Artists, ", ")
	}
	if i.AlbumArtist != "" {
		return i.AlbumArtist
	}
	return "Unknown artist"
}

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var validID = regexp.MustCompile("^[a-zA-Z0-9_-]+$")
var validToken = regexp.MustCompile("^[a-zA-Z0-9._~-]+$")
var unauthorized = errors.New("session expired or incorrect username/password")

func validBase(base string) bool {
	u, e := url.Parse(base)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(base, "?#")
}
func randomID() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (s session) valid() bool {
	return validBase(s.Base) && validID.MatchString(s.Device) && validID.MatchString(s.User) && validToken.MatchString(s.Token)
}
func (s session) authorize(r *http.Request) {
	a := fmt.Sprintf(`MediaBrowser Client="tmus", Device="Linux", DeviceId="%s", Version="2.0"`, s.Device)
	if s.Token != "" {
		a += `, Token="` + s.Token + `"`
	}
	r.Header.Set("Authorization", a)
}
func (s session) request(method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, method, s.Base+path, &body)
	if err != nil {
		return err
	}
	s.authorize(r)
	r.Header.Set("Accept", "application/json")
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return unauthorized
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("Jellyfin returned HTTP %d", res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}
func (s *session) login(password string) error {
	s.Device = randomID()
	var reply struct {
		AccessToken string
		User        struct{ ID string }
	}
	if err := s.request("POST", "/Users/AuthenticateByName", map[string]string{"Username": s.Name, "Pw": password}, &reply); err != nil {
		return err
	}
	s.User, s.Token = reply.User.ID, reply.AccessToken
	if !s.valid() {
		return errors.New("invalid Jellyfin login response")
	}
	return nil
}
func (s session) logout() error { return s.request("POST", "/Sessions/Logout", struct{}{}, nil) }
func (s session) items(kind, playlist string) ([]item, error) {
	path := "/Items"
	q := url.Values{"UserId": {s.User}, "EnableImages": {"false"}, "EnableUserData": {"true"}, "Limit": {"500"}}
	if playlist != "" {
		if !validID.MatchString(playlist) {
			return nil, errors.New("invalid playlist")
		}
		path = "/Playlists/" + playlist + "/Items"
	} else {
		q.Set("Recursive", "true")
		q.Set("IncludeItemTypes", kind)
		q.Set("SortBy", "SortName")
		if kind == "Audio" {
			q.Set("SortBy", "AlbumArtist,Album,ParentIndexNumber,IndexNumber,SortName")
		}
	}
	var all []item
	for offset := 0; ; {
		q.Set("StartIndex", fmt.Sprint(offset))
		var page struct {
			Items            []item
			TotalRecordCount int
		}
		if err := s.request("GET", path+"?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		for _, i := range page.Items {
			if !validID.MatchString(i.ID) || playlist != "" && i.Type != "Audio" {
				continue
			}
			if i.Name == "" {
				i.Name = "Untitled"
			}
			all = append(all, i)
		}
		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.TotalRecordCount {
			return all, nil
		}
	}
}
func keyring(action string, s session) (session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	args := []string{action}
	if action == "store" {
		args = append(args, "--label=tmus Jellyfin session")
	}
	cmd := exec.CommandContext(ctx, "secret-tool", append(args, "application", "tmus", "profile", "default")...)
	if action == "store" {
		b, _ := json.Marshal([]string{s.Base, s.Name, s.Device, s.User, s.Token})
		cmd.Stdin = bytes.NewReader(b)
	}
	b, err := cmd.Output()
	if err != nil || action != "lookup" {
		return s, err
	}
	var a []string
	if json.Unmarshal(b, &a) == nil && len(a) == 5 {
		s = session{a[0], a[1], a[2], a[3], a[4]}
		if s.valid() {
			return s, nil
		}
	}
	return session{}, errors.New("invalid saved session")
}
