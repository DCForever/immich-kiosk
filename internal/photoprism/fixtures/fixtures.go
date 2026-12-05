// Package fixtures is a small fake of the PhotoPrism /api/v1 endpoints the kiosk calls.
//
// It serves one synthetic album and three of the repo's own demo JPEGs, and it
// accepts only the dummy Bearer token Token. It exists so the kiosk can run a
// slideshow on localhost without a live PhotoPrism. It never touches the
// network beyond its own listener; see Listen.
package fixtures

import (
	"crypto/sha1" //nolint:gosec // PhotoPrism file hashes are SHA1; this is not a security use
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// Token is the only Bearer token the fixture API accepts. It is a dummy value.
	Token = "fixture-token"
	// PreviewToken and DownloadToken are returned in X-Preview-Token / X-Download-Token.
	PreviewToken  = "fixture-preview"
	DownloadToken = "fixture-download"
	// AlbumUID is a PhotoPrism-style UID: 16+ characters from a-z and 2-7.
	AlbumUID   = "fixturealbumaaaa"
	albumTitle = "2024-06 Fixture Sample"
	// Version is returned by GET /api/v1/config.
	Version = "251010-fixture"

	imageWidth  = 2560
	imageHeight = 1440
)

// albumDescription is synthetic story text with paragraph breaks. It names no real person or place.
const albumDescription = "A made-up garden path runs past a low stone wall, where a white cat sits in the afternoon sun.\n\n" +
	"Inside, a wall lamp is already on. The light is warm and the room is quiet.\n\n" +
	"This text exists only so a story overlay has several paragraphs to lay out at 1080p and 4K."

// File is one file of a photo, in PhotoPrism's JSON shape.
type File struct {
	UID       string `json:"UID"`
	PhotoUID  string `json:"PhotoUID"`
	Name      string `json:"Name"`
	Hash      string `json:"Hash"`
	Size      int64  `json:"Size"`
	Primary   bool   `json:"Primary"`
	FileType  string `json:"FileType"`
	MediaType string `json:"MediaType"`
	Mime      string `json:"Mime"`
	Width     int    `json:"Width"`
	Height    int    `json:"Height"`
}

// Album is an album in PhotoPrism's JSON shape (entity.Album).
type Album struct {
	UID         string `json:"UID"`
	Slug        string `json:"Slug"`
	Type        string `json:"Type"`
	Title       string `json:"Title"`
	Caption     string `json:"Caption"`
	Description string `json:"Description"`
	Notes       string `json:"Notes"`
	PhotoCount  int    `json:"PhotoCount"`
}

// Photo is a merged photo search result (search.Photo). Albums is only set on the detail response.
type Photo struct {
	ID           string    `json:"ID"`
	UID          string    `json:"UID"`
	Type         string    `json:"Type"`
	TakenAt      time.Time `json:"TakenAt"`
	TakenAtLocal time.Time `json:"TakenAtLocal"`
	TimeZone     string    `json:"TimeZone"`
	Title        string    `json:"Title"`
	Caption      string    `json:"Caption"`
	Description  string    `json:"Description"`
	Year         int       `json:"Year"`
	Month        int       `json:"Month"`
	Day          int       `json:"Day"`
	Favorite     bool      `json:"Favorite"`
	Iso          int       `json:"Iso"`
	FocalLength  int       `json:"FocalLength"`
	FNumber      float64   `json:"FNumber"`
	Exposure     string    `json:"Exposure"`
	CameraMake   string    `json:"CameraMake"`
	CameraModel  string    `json:"CameraModel"`
	FileUID      string    `json:"FileUID"`
	FileName     string    `json:"FileName"`
	Hash         string    `json:"Hash"`
	Width        int       `json:"Width"`
	Height       int       `json:"Height"`
	Portrait     bool      `json:"Portrait"`
	Merged       bool      `json:"Merged"`
	Files        []File    `json:"Files"`
	Albums       []Album   `json:"Albums,omitempty"`
}

// spec describes one fixture photo; the asset file is read from the assets directory.
type spec struct {
	asset       string
	uid         string
	title       string
	description string
	takenAt     time.Time
}

// Catalogue order is oldest first. TakenAt differs so order=newest is stable:
// portrait.jpeg, then demo_2.jpg, then demo_1.jpg.
var specs = []spec{
	{"demo_1.jpg", "fixturephotoaaaaaaa", "Fixture cat", "A white cat in a sample photo.", time.Date(2024, 6, 1, 15, 0, 0, 0, time.UTC)},
	{"demo_2.jpg", "fixturephotobbbbbbb", "Fixture lamp", "A wall lamp in a sample photo.", time.Date(2024, 6, 2, 15, 0, 0, 0, time.UTC)},
	{"portrait.jpeg", "fixturephotoccccccc", "Fixture group", "A sample photo with demo images.", time.Date(2024, 6, 3, 15, 0, 0, 0, time.UTC)},
}

// Catalogue is the fixture album, its photos (oldest first), and the JPEG bytes by file hash.
type Catalogue struct {
	Album  Album
	Photos []Photo
	images map[string][]byte
}

// Load reads the three demo JPEGs from assetsDir and builds the catalogue.
// Each Hash is the lowercase hex SHA1 of the file, as PhotoPrism computes it.
func Load(assetsDir string) (*Catalogue, error) {
	c := &Catalogue{
		Album: Album{
			UID:         AlbumUID,
			Slug:        "2024-06-fixture-sample",
			Type:        "album",
			Title:       albumTitle,
			Description: albumDescription,
			PhotoCount:  len(specs),
		},
		images: make(map[string][]byte, len(specs)),
	}
	for i, s := range specs {
		data, err := os.ReadFile(filepath.Join(assetsDir, s.asset)) //nolint:gosec // fixed asset names under a caller-chosen directory
		if err != nil {
			return nil, fmt.Errorf("fixtures: read asset: %w", err)
		}
		sum := sha1.Sum(data) //nolint:gosec // see import comment
		hash := hex.EncodeToString(sum[:])
		c.images[hash] = data
		c.Photos = append(c.Photos, newPhoto(i, s, hash, int64(len(data))))
	}
	return c, nil
}

func newPhoto(i int, s spec, hash string, size int64) Photo {
	fileUID := "fixturefile" + strings.Repeat(string(rune('a'+i)), 8)
	// PhotoPrism sends TakenAtLocal as the local wall-clock time with a Z suffix.
	local := time.Date(s.takenAt.Year(), s.takenAt.Month(), s.takenAt.Day(), 8, 0, 0, 0, time.UTC)
	return Photo{
		ID:           fmt.Sprintf("%d-%d", i+1, i+1),
		UID:          s.uid,
		Type:         "image",
		TakenAt:      s.takenAt,
		TakenAtLocal: local,
		TimeZone:     "America/Los_Angeles",
		Title:        s.title,
		Caption:      s.description,
		Description:  s.description,
		Year:         s.takenAt.Year(),
		Month:        int(s.takenAt.Month()),
		Day:          s.takenAt.Day(),
		Iso:          100,
		FocalLength:  35,
		FNumber:      2.8,
		Exposure:     "1/250",
		CameraMake:   "FixtureCam",
		CameraModel:  "Model A",
		FileUID:      fileUID,
		FileName:     s.asset,
		Hash:         hash,
		Width:        imageWidth,
		Height:       imageHeight,
		Merged:       true,
		Files: []File{{
			UID:       fileUID,
			PhotoUID:  s.uid,
			Name:      s.asset,
			Hash:      hash,
			Size:      size,
			Primary:   true,
			FileType:  "jpg",
			MediaType: "image",
			Mime:      "image/jpeg",
			Width:     imageWidth,
			Height:    imageHeight,
		}},
	}
}

// photosSorted returns copies of the photos ordered by TakenAt. Any order other
// than "oldest" is newest first, so order=random is deterministic.
func (c *Catalogue) photosSorted(order string) []Photo {
	out := make([]Photo, len(c.Photos))
	copy(out, c.Photos)
	sort.SliceStable(out, func(a, b int) bool {
		if order == "oldest" {
			return out[a].TakenAt.Before(out[b].TakenAt)
		}
		return out[a].TakenAt.After(out[b].TakenAt)
	})
	return out
}

// photoByUID returns a copy of the photo with the given UID.
func (c *Catalogue) photoByUID(uid string) (Photo, bool) {
	for _, p := range c.Photos {
		if p.UID == uid {
			return p, true
		}
	}
	return Photo{}, false
}

// image returns the JPEG bytes for a file hash.
func (c *Catalogue) image(hash string) ([]byte, bool) {
	data, ok := c.images[hash]
	return data, ok
}
