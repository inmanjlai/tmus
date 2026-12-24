package main

/*
#cgo pkg-config: mpv
#include <stdlib.h>
#include <mpv/client.h>
static int command(mpv_handle *h,char *a,char *b,char *c){
 const char *args[]={a,b,c,NULL};
 return mpv_command(h,args);
}
static double number(mpv_handle *h,char *key){
 double val=0;
 mpv_get_property(h,key,MPV_FORMAT_DOUBLE,&val);
 return val;
}
static int poll(mpv_handle *h){
 for(;;){
 mpv_event *ev=mpv_wait_event(h,0);
 if(ev->event_id==MPV_EVENT_NONE)return 0;
 if(ev->event_id==MPV_EVENT_FILE_LOADED)return 1;
 if(ev->event_id==MPV_EVENT_END_FILE){
 mpv_event_end_file *end=ev->data;
 if(end->reason==MPV_END_FILE_REASON_EOF)return 2;
 if(end->reason==MPV_END_FILE_REASON_ERROR)return -1;
 }
 }
}
*/
import "C"
import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"unsafe"
)

type audio struct {
	h      *C.mpv_handle
	proxy  *http.Server
	prefix string
}

func cstr(s string) *C.char {
	if s == "" {
		return nil
	}
	return C.CString(s)
}
func free(s *C.char) { C.free(unsafe.Pointer(s)) }
func (a *audio) send(op, x, y string) bool {
	p, q, r := cstr(op), cstr(x), cstr(y)
	defer free(p)
	defer free(q)
	defer free(r)
	return C.command(a.h, p, q, r) >= 0
}
func (a *audio) number(k string) float64 {
	p := cstr(k)
	defer free(p)
	return float64(C.number(a.h, p))
}
func (a *audio) poll() int { return int(C.poll(a.h)) }
func (a *audio) close() {
	if a.proxy != nil {
		a.proxy.Close()
	}
	if a.h != nil {
		C.mpv_terminate_destroy(a.h)
	}
}

// Keep credentials out of mpv URLs and metadata. Forward only audio and byte ranges.
func (s session) stream(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/")
	if !validID.MatchString(id) || r.Method != "GET" {
		http.NotFound(w, r)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", s.Base+"/Audio/"+id+"/stream?Static=true", nil)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	s.authorize(req)
	if v := r.Header.Get("Range"); v != "" {
		req.Header.Set("Range", v)
	}
	res, err := client.Do(req)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 206 {
		w.WriteHeader(502)
		return
	}
	for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := res.Header.Get(k); v != "" {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, res.Body)
}
func newAudio(s session, driver string) (*audio, error) {
	a := &audio{h: C.mpv_create()}
	if a.h == nil {
		return nil, errors.New("cannot create libmpv player")
	}
	opts := map[string]string{"vid": "no", "audio-display": "no", "volume": "75", "ytdl": "no", "load-unsafe-playlists": "no"}
	if driver != "" {
		opts["ao"] = driver
	}
	for k, v := range opts {
		p, q := cstr(k), cstr(v)
		code := C.mpv_set_option_string(a.h, p, q)
		free(p)
		free(q)
		if code < 0 {
			a.close()
			return nil, errors.New("unsupported mpv option " + k)
		}
	}
	if C.mpv_initialize(a.h) < 0 {
		a.close()
		return nil, errors.New("cannot initialize mpv")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		a.close()
		return nil, err
	}
	path := "/" + randomID()
	a.prefix = "http://" + l.Addr().String() + path + "/"
	a.proxy = &http.Server{Handler: http.StripPrefix(path, http.HandlerFunc(s.stream))}
	go a.proxy.Serve(l)
	return a, nil
}
