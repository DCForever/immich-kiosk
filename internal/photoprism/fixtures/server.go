package fixtures

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const apiPrefix = "/api/v1"

// thumbSizes are the stock PhotoPrism fit sizes the kiosk tries, in order.
var thumbSizes = map[string]bool{"fit_720": true, "fit_1280": true, "fit_1920": true}

// NewHandler returns the fixture API. Every path needs "Authorization: Bearer fixture-token".
// Only GET is served; the kiosk does not write to PhotoPrism.
func NewHandler(c *Catalogue) http.Handler {
	s := &server{cat: c}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+apiPrefix+"/config", s.config)
	mux.HandleFunc("GET "+apiPrefix+"/photos", s.photos)
	mux.HandleFunc("GET "+apiPrefix+"/photos/{uid}", s.photo)
	mux.HandleFunc("GET "+apiPrefix+"/albums", s.albums)
	mux.HandleFunc("GET "+apiPrefix+"/subjects", s.empty)
	mux.HandleFunc("GET "+apiPrefix+"/labels", s.empty)
	mux.HandleFunc("GET "+apiPrefix+"/t/{hash}/{token}/{size}", s.thumbnail)
	mux.HandleFunc("GET "+apiPrefix+"/videos/{hash}/{token}/avc", http.NotFound)
	return requireToken(mux)
}

type server struct {
	cat *Catalogue
}

// requireToken answers 401 unless the request carries the dummy Bearer token.
func requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+Token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Preview-Token", PreviewToken)
	w.Header().Set("X-Download-Token", DownloadToken)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) config(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]string{"Version": Version})
}

// photos serves GET /api/v1/photos. It honors s (album UID), count, order,
// q=uid:<id>, favorite=true, and label. Other q filters are ignored. Stock
// PhotoPrism does not put album membership on list results, so neither does this.
func (s *server) photos(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list := s.cat.photosSorted(q.Get("order"))

	if scope := q.Get("s"); scope != "" && scope != AlbumUID {
		list = nil
	}
	if q.Get("label") != "" || q.Get("favorite") == "true" {
		list = nil // no labels, and no favourite photos, in the fixture
	}
	if uid, ok := strings.CutPrefix(q.Get("q"), "uid:"); ok {
		list = filterUID(list, uid)
	}
	if n, err := strconv.Atoi(q.Get("count")); err == nil && n >= 0 && n < len(list) {
		list = list[:n]
	}
	if list == nil {
		list = []Photo{}
	}
	writeJSON(w, list)
}

func filterUID(list []Photo, uid string) []Photo {
	var out []Photo
	for _, p := range list {
		if p.UID == uid {
			out = append(out, p)
		}
	}
	return out
}

// photo serves GET /api/v1/photos/{uid}. Like stock PhotoPrism it adds Albums.
func (s *server) photo(w http.ResponseWriter, r *http.Request) {
	p, ok := s.cat.photoByUID(r.PathValue("uid"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	p.Albums = []Album{s.cat.Album}
	writeJSON(w, p)
}

// albums serves GET /api/v1/albums. The only album has Type "album", so any
// other type filter (for example "folder") matches nothing.
func (s *server) albums(w http.ResponseWriter, r *http.Request) {
	list := []Album{}
	if t := r.URL.Query().Get("type"); t == "" || t == "album" {
		list = append(list, s.cat.Album)
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("count")); err == nil && n >= 0 && n < len(list) {
		list = list[:n]
	}
	writeJSON(w, list)
}

// empty serves GET /api/v1/subjects and /api/v1/labels: no people and no labels.
func (s *server) empty(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, []struct{}{})
}

// thumbnail serves GET /api/v1/t/{hash}/{token}/{size} with the full JPEG for every size.
// The kiosk uses "public" as the token when it has none.
func (s *server) thumbnail(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if token != PreviewToken && token != "public" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	data, ok := s.cat.image(r.PathValue("hash"))
	if !ok || !thumbSizes[r.PathValue("size")] {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// Listen opens a TCP listener on addr. It refuses any host that is not a loopback
// IP address, so the fixture cannot be reached from the LAN.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("fixtures: bad listen address %q: %w", addr, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("fixtures: listen address %q must use a loopback IP such as 127.0.0.1", addr)
	}
	return net.Listen("tcp", addr)
}

// FindAssetsDir walks up from start until it finds a directory holding assets/demo_1.jpg.
func FindAssetsDir(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, "assets")
		if _, err := os.Stat(filepath.Join(candidate, "demo_1.jpg")); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("fixtures: assets/demo_1.jpg not found; pass -assets")
		}
		dir = parent
	}
}
