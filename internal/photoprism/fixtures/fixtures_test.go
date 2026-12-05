package fixtures_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg" // register the JPEG decoder for image.Decode
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/damongolding/immich-kiosk/internal/config"
	"github.com/damongolding/immich-kiosk/internal/photoprism"
	"github.com/damongolding/immich-kiosk/internal/photoprism/fixtures"
)

// Lowercase hex SHA1 of the three demo JPEGs at feature/photoprism 1f0a6596.
// If an asset changes, these change on purpose: update them and say so in the PR.
var wantHashes = map[string]string{
	"demo_1.jpg":    "fb6e894e17a07f8a0c1a8ffefcdec565c769fbbe",
	"demo_2.jpg":    "ed891d6684cc77314b01d3d90508412476d4ad58",
	"portrait.jpeg": "54f5b938cc31b5c0367b4dc332db69acb4218ba7",
}

func assetsDir(t *testing.T) string {
	t.Helper()
	dir, err := fixtures.FindAssetsDir(".")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func newServer(t *testing.T) (*httptest.Server, *fixtures.Catalogue) {
	t.Helper()
	cat, err := fixtures.Load(assetsDir(t))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(fixtures.NewHandler(cat))
	t.Cleanup(srv.Close)
	return srv, cat
}

// get sends a GET with the given Authorization header value ("" sends none).
func get(t *testing.T, srv *httptest.Server, path, auth string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

func getOK(t *testing.T, srv *httptest.Server, path string) (*http.Response, []byte) {
	t.Helper()
	resp, body := get(t, srv, path, "Bearer "+fixtures.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200 (%s)", path, resp.StatusCode, body)
	}
	return resp, body
}

func decodePhotos(t *testing.T, body []byte) []fixtures.Photo {
	t.Helper()
	var list []fixtures.Photo
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode photos: %v (%s)", err, body)
	}
	return list
}

func uids(list []fixtures.Photo) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = p.FileName
	}
	return out
}

func TestAuth_RejectsAnythingButFixtureToken(t *testing.T) {
	srv, cat := newServer(t)
	hash := cat.Photos[0].Hash
	paths := []string{
		"/api/v1/config",
		"/api/v1/photos?count=1",
		"/api/v1/photos/" + cat.Photos[0].UID,
		"/api/v1/albums?count=500&type=album",
		"/api/v1/subjects?count=500&type=person",
		"/api/v1/labels?count=500",
		"/api/v1/t/" + hash + "/" + fixtures.PreviewToken + "/fit_720",
	}
	for _, path := range paths {
		for _, auth := range []string{"", "Bearer ", "Bearer wrong-token", "Basic " + fixtures.Token, fixtures.Token} {
			if resp, _ := get(t, srv, path, auth); resp.StatusCode != http.StatusUnauthorized {
				t.Errorf("GET %s with Authorization %q = %d, want 401", path, auth, resp.StatusCode)
			}
		}
		if resp, _ := get(t, srv, path, "Bearer "+fixtures.Token); resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s with the fixture token = %d, want 200", path, resp.StatusCode)
		}
	}
}

func TestPhotos_ListHeadersScopeCountOrder(t *testing.T) {
	srv, _ := newServer(t)
	base := "/api/v1/photos?merged=true&primary=true"

	resp, body := getOK(t, srv, base+"&count=30&order=newest&s="+fixtures.AlbumUID)
	if resp.Header.Get("X-Preview-Token") != fixtures.PreviewToken || resp.Header.Get("X-Download-Token") != fixtures.DownloadToken {
		t.Errorf("token headers = %q / %q", resp.Header.Get("X-Preview-Token"), resp.Header.Get("X-Download-Token"))
	}
	got := decodePhotos(t, body)
	if want := []string{"portrait.jpeg", "demo_2.jpg", "demo_1.jpg"}; strings.Join(uids(got), ",") != strings.Join(want, ",") {
		t.Errorf("order=newest = %v, want %v", uids(got), want)
	}

	_, body = getOK(t, srv, base+"&count=30&order=oldest&s="+fixtures.AlbumUID)
	if got := uids(decodePhotos(t, body)); got[0] != "demo_1.jpg" || got[2] != "portrait.jpeg" {
		t.Errorf("order=oldest = %v", got)
	}

	_, body = getOK(t, srv, base+"&count=1&order=newest")
	if got := decodePhotos(t, body); len(got) != 1 {
		t.Errorf("count=1 returned %d photos", len(got))
	}

	// Empty scope and the fixture album both return all three; another album UID returns none.
	_, body = getOK(t, srv, base+"&count=30&order=random")
	if got := decodePhotos(t, body); len(got) != 3 {
		t.Errorf("no scope returned %d photos, want 3", len(got))
	}
	_, body = getOK(t, srv, base+"&count=30&s=someotheralbumuid")
	if got := string(bytes.TrimSpace(body)); got != "[]" {
		t.Errorf("other album scope = %s, want []", got)
	}
}

func TestPhotos_ListShapeMatchesClientNeeds(t *testing.T) {
	srv, _ := newServer(t)
	_, body := getOK(t, srv, "/api/v1/photos?count=30&order=newest")
	got := decodePhotos(t, body)
	for _, p := range got {
		if p.UID == "" || p.Hash == "" || len(p.Files) != 1 || !p.Files[0].Primary || p.Files[0].Hash != p.Hash {
			t.Errorf("photo %q needs UID, Hash, and one primary file with the same Hash: %+v", p.FileName, p)
		}
		if p.Type != "image" || p.Width != 2560 || p.Height != 1440 || p.TakenAt.IsZero() || p.TakenAtLocal.IsZero() {
			t.Errorf("photo %q has wrong type, size, or dates: %+v", p.FileName, p)
		}
		if len(p.Albums) != 0 {
			t.Errorf("list result %q has Albums; stock PhotoPrism does not send them on the list", p.FileName)
		}
	}
}

func TestPhotos_QueryFilters(t *testing.T) {
	srv, cat := newServer(t)
	uid := cat.Photos[1].UID

	// AssetInfo: count=1&merged=true&primary=true&q=uid:<id>
	_, body := getOK(t, srv, "/api/v1/photos?count=1&merged=true&primary=true&q=uid:"+uid)
	if got := decodePhotos(t, body); len(got) != 1 || got[0].UID != uid {
		t.Errorf("q=uid: returned %v", uids(got))
	}
	for _, path := range []string{"/api/v1/photos?favorite=true&count=1", "/api/v1/photos?label=cat&count=30"} {
		_, body := getOK(t, srv, path)
		if got := string(bytes.TrimSpace(body)); got != "[]" {
			t.Errorf("%s = %s, want []", path, got)
		}
	}
}

func TestAlbums_DescriptionOnTheWire(t *testing.T) {
	srv, _ := newServer(t)
	_, body := getOK(t, srv, "/api/v1/albums?count=500&type=album")

	var raw []map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1 {
		t.Fatalf("got %d albums, want 1", len(raw))
	}
	a := raw[0]
	if a["UID"] != fixtures.AlbumUID || a["Type"] != "album" || a["Title"] != "2024-06 Fixture Sample" || a["PhotoCount"] != float64(3) {
		t.Errorf("album = %v", a)
	}
	desc, _ := a["Description"].(string)
	if strings.Count(desc, "\n\n") < 2 {
		t.Errorf("Description should have at least three paragraphs: %q", desc)
	}
	if _, ok := a["Caption"]; !ok {
		t.Error("album has no Caption key")
	}
	if _, ok := a["Notes"]; !ok {
		t.Error("album has no Notes key")
	}
	if !regexp.MustCompile(`^[a-z2-7]{16,}$`).MatchString(fixtures.AlbumUID) {
		t.Errorf("AlbumUID %q is not PhotoPrism-style (>=16 chars of a-z2-7)", fixtures.AlbumUID)
	}

	_, body = getOK(t, srv, "/api/v1/albums?count=500&type=folder")
	if got := string(bytes.TrimSpace(body)); got != "[]" {
		t.Errorf("type=folder = %s, want []", got)
	}
}

func TestPhotoDetail_HasAlbumsAndUnknownIs404(t *testing.T) {
	srv, cat := newServer(t)
	p := cat.Photos[0]

	_, body := getOK(t, srv, "/api/v1/photos/"+p.UID)
	var got fixtures.Photo
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if got.UID != p.UID || len(got.Albums) != 1 || got.Albums[0].UID != fixtures.AlbumUID || got.Albums[0].Title == "" || got.Albums[0].Description == "" {
		t.Errorf("detail = %+v", got)
	}

	if resp, _ := get(t, srv, "/api/v1/photos/unknownuid", "Bearer "+fixtures.Token); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown uid = %d, want 404", resp.StatusCode)
	}
}

func TestThumbnail_ServesTheAssetBytes(t *testing.T) {
	srv, cat := newServer(t)
	dir := assetsDir(t)

	for _, p := range cat.Photos {
		if want := wantHashes[p.FileName]; p.Hash != want {
			t.Errorf("%s Hash = %s, want SHA1 %s", p.FileName, p.Hash, want)
		}
		want, err := os.ReadFile(filepath.Join(dir, p.FileName))
		if err != nil {
			t.Fatal(err)
		}
		for _, size := range []string{"fit_720", "fit_1280", "fit_1920"} {
			resp, body := getOK(t, srv, "/api/v1/t/"+p.Hash+"/"+fixtures.PreviewToken+"/"+size)
			if ct := resp.Header.Get("Content-Type"); ct != "image/jpeg" {
				t.Errorf("%s %s Content-Type = %q", p.FileName, size, ct)
			}
			if !bytes.Equal(body, want) {
				t.Errorf("%s %s bytes differ from assets/%s", p.FileName, size, p.FileName)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
			if err != nil || cfg.Width != 2560 || cfg.Height != 1440 {
				t.Errorf("%s %s decodes to %+v, err %v", p.FileName, size, cfg, err)
			}
		}
	}

	hash := cat.Photos[0].Hash
	// The kiosk falls back to the token "public" when it has none.
	if resp, _ := get(t, srv, "/api/v1/t/"+hash+"/public/fit_720", "Bearer "+fixtures.Token); resp.StatusCode != http.StatusOK {
		t.Errorf("token public = %d, want 200", resp.StatusCode)
	}
	for path, want := range map[string]int{
		"/api/v1/t/" + hash + "/not-the-token/fit_720":                      http.StatusUnauthorized,
		"/api/v1/t/0000000000000000000000000000000000000000/public/fit_720": http.StatusNotFound,
		"/api/v1/t/" + hash + "/public/fit_9999":                            http.StatusNotFound,
	} {
		if resp, _ := get(t, srv, path, "Bearer "+fixtures.Token); resp.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, resp.StatusCode, want)
		}
	}
}

func TestConfig_ServerVersion(t *testing.T) {
	srv, _ := newServer(t)
	client := photoprism.NewClient(srv.URL, fixtures.Token)
	client.HTTPClient = srv.Client()
	if got := client.ServerVersion(context.Background()); got != fixtures.Version {
		t.Errorf("ServerVersion = %q, want %q", got, fixtures.Version)
	}
}

func TestSubjectsLabelsVideo(t *testing.T) {
	srv, cat := newServer(t)
	for _, path := range []string{"/api/v1/subjects?count=500&type=person", "/api/v1/labels?count=500"} {
		_, body := getOK(t, srv, path)
		if got := string(bytes.TrimSpace(body)); got != "[]" {
			t.Errorf("%s = %s, want []", path, got)
		}
	}
	path := "/api/v1/videos/" + cat.Photos[0].Hash + "/" + fixtures.PreviewToken + "/avc"
	if resp, _ := get(t, srv, path, "Bearer "+fixtures.Token); resp.StatusCode != http.StatusNotFound {
		t.Errorf("video = %d, want 404 (image-only fixture)", resp.StatusCode)
	}
}

func TestFixtureTextNamesNoRealPeople(t *testing.T) {
	_, cat := newServer(t)
	data, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"Clark", "Adrianne", "Daniel"} {
		if strings.Contains(string(data), banned) {
			t.Errorf("fixture data contains %q", banned)
		}
	}
}

func TestListen_LoopbackOnly(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0", ":0", "[::]:0", "localhost:0", "10.0.0.5:13242", "192.168.1.2:0", "127.0.0.1", "not an address"} {
		if ln, err := fixtures.Listen(addr); err == nil {
			_ = ln.Close()
			t.Errorf("Listen(%q) succeeded, want an error", addr)
		}
	}
	ln, err := fixtures.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen(127.0.0.1:0): %v", err)
	}
	defer ln.Close()
	if !strings.HasPrefix(ln.Addr().String(), "127.0.0.1:") {
		t.Errorf("listening on %s", ln.Addr())
	}
}

// TestKioskClientReadsTheFixture runs the kiosk's own PhotoPrism provider against the fixture.
func TestKioskClientReadsTheFixture(t *testing.T) {
	srv, cat := newServer(t)

	cfg := config.Config{}
	cfg.PhotoprismURL = srv.URL
	cfg.PhotoprismToken = fixtures.Token
	cfg.Kiosk.Cache = false
	cfg.Duration = 60
	p := photoprism.NewProvider(context.Background(), cfg)

	albums, err := p.AllAlbums("req", "dev")
	if err != nil || len(albums) != 1 || albums[0].ID != fixtures.AlbumUID || albums[0].AlbumName != "2024-06 Fixture Sample" {
		t.Fatalf("AllAlbums = %+v, err %v", albums, err)
	}
	if n, err := p.AlbumImageCount(fixtures.AlbumUID, "req", "dev"); err != nil || n != 3 {
		t.Errorf("AlbumImageCount = %d, err %v", n, err)
	}

	if err := p.AssetFromAlbum(fixtures.AlbumUID, "newest", "req", "dev"); err != nil {
		t.Fatal(err)
	}
	asset := p.DisplayAsset("req", "dev")
	newest := cat.Photos[2]
	if asset.ID != newest.UID || asset.ExifInfo.Description != newest.Description || asset.LocalDateTime.IsZero() {
		t.Errorf("DisplayAsset = %+v", asset)
	}
	body, contentType, err := p.ImagePreview()
	if err != nil || contentType != "image/jpeg" || len(body) == 0 {
		t.Fatalf("ImagePreview: %d bytes, %q, err %v", len(body), contentType, err)
	}
	if _, _, err := image.Decode(bytes.NewReader(body)); err != nil {
		t.Errorf("preview is not a decodable JPEG: %v", err)
	}
}

// TestKioskClientRejectsABadToken checks the client path end to end: a wrong token fails.
func TestKioskClientRejectsABadToken(t *testing.T) {
	srv, _ := newServer(t)
	cfg := config.Config{}
	cfg.PhotoprismURL = srv.URL
	cfg.PhotoprismToken = "not-the-fixture-token"
	cfg.Kiosk.Cache = false
	p := photoprism.NewProvider(context.Background(), cfg)
	if _, err := p.AllAlbums("req", "dev"); err == nil {
		t.Error("AllAlbums with a bad token succeeded, want an error")
	}
}
