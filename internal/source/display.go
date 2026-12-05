// Package source defines the shared media-source abstraction used by the kiosk.
// Types here are backend-agnostic so that both Immich and PhotoPrism can provide assets.
package source

import (
	"errors"
	"strings"
	"time"

	"github.com/damongolding/immich-kiosk/internal/kiosk"
)

// BirthDate is a date string (YYYY-MM-DD) with a Time() method for age calculation.
type BirthDate string

// Time parses the birth date and returns it as time.Time.
func (b BirthDate) Time() (time.Time, error) {
	if string(b) == "" {
		return time.Time{}, errors.New("empty birth date")
	}
	return time.Parse("2006-01-02", string(b))
}

// Person is a person/subject that may appear in an asset.
type Person struct {
	ID        string
	Name      string
	BirthDate BirthDate
}

// Tag is a label/tag on an asset.
type Tag struct {
	ID    string
	Name  string
	Value string
	Color string
}

// Tags is a slice of Tag (used for display and HasTag checks).
type Tags []Tag

// Get returns a Tag by value or ID (case-insensitive), or an error if not found.
func (t Tags) Get(tagValue string) (Tag, error) {
	for _, tag := range t {
		if strings.EqualFold(tag.Value, tagValue) || strings.EqualFold(tag.ID, tagValue) {
			return tag, nil
		}
	}
	return Tag{}, errors.New("tag not found")
}

// Album is an album that can contain assets.
// Description, Caption, and Notes are optional story fields (PhotoPrism album
// Description/Caption/Notes). They are plain text, not HTML.
type Album struct {
	ID          string
	AlbumName   string
	Description string
	Caption     string
	Notes       string
}

// Albums is a slice of Album (e.g. AppearsIn).
type Albums []Album

// ExifInfo holds EXIF-like metadata for display (location, camera, rating, etc.).
type ExifInfo struct {
	City             string
	Country          string
	DateTimeOriginal time.Time
	Description      string
	ExifImageHeight  int
	ExifImageWidth   int
	ExposureTime     string
	FileSizeInByte   int
	FNumber          float64
	FocalLength      float64
	Iso              int
	Latitude         float64
	LensModel        string
	Longitude        float64
	Make             string
	Model            string
	ModifyDate       time.Time
	Orientation      string
	Rating           int
	State            string
	TimeZone         string
}

// Owner is the owner of an asset (for display).
type Owner struct {
	ID    string
	Email string
	Name  string
}

// AssetType is the type of media (image, video, etc.).
type AssetType string

const (
	TypeImage AssetType = "IMAGE"
	TypeVideo AssetType = "VIDEO"
)

// DisplayAsset is the source-agnostic representation of an asset for display.
// Routes and templates use this type only. Backends (Immich, PhotoPrism) map their
// API responses into DisplayAsset.
//
// Fields used by templates: ID, Type, People, Tags, AppearsIn, ExifInfo, Owner,
// IsFavorite, IsPortrait, LocalDateTime, MemoryTitle, LivePhotoVideoID,
// OriginalMimeType, ServedMimeType. SelectedUser and UserOwnsAsset are set when
// building the asset for the view. HasTag(tagValue) checks Tags.
type DisplayAsset struct {
	ID               string
	Type             AssetType
	OriginalMimeType string
	ServedMimeType   string
	LocalDateTime    time.Time
	LivePhotoVideoID string
	MemoryTitle      string
	OriginalFileName string

	People    []Person
	Tags      Tags
	AppearsIn Albums
	// Albums carries source albums for this asset, including story fields, when
	// the backend provided them (PhotoPrism: GET /api/v1/photos/{uid} Albums[]).
	// AppearsIn is the album-name overlay list and is filled by a separate change.
	Albums   Albums
	ExifInfo ExifInfo
	Owner    Owner

	IsFavorite  bool
	IsPortrait  bool
	IsLandscape bool

	Bucket   kiosk.Source
	BucketID string

	// FaceCenterX and FaceCenterY are the center of detected faces as percentages
	// of the image. Zero means no face position is available.
	FaceCenterX float64
	FaceCenterY float64

	// Set when building view data from config (for template logic).
	SelectedUser  string
	UserOwnsAsset bool
}

// TimeRange indicates which date range was used for a memories collage.
type TimeRange int

const (
	TimeRangeExactDate TimeRange = iota
	TimeRangeWeek
	TimeRangeMonth
)

// MinCollageAssets is the minimum number of photos required to show a memories collage.
const MinCollageAssets = 3

// MaxCollageAssets is the maximum number of photos in a memories collage.
const MaxCollageAssets = 16

// MemoriesCollage represents a single memories moment: 3–16 photos from a chosen past year (exact date, week, or month).
type MemoriesCollage struct {
	Year      int            // The chosen past year (e.g. 2007)
	Assets    []DisplayAsset // 3–16 photos from that year's date range
	YearsAgo  int            // Current year minus Year (for caption "X years ago")
	TimeRange TimeRange      // Which range was used: ExactDate, Week, or Month
}

// IsoWeekRange returns the Monday and Sunday of the ISO week (Mon–Sun) containing t.
// Per ISO 8601, the week starts on Monday.
func IsoWeekRange(t time.Time) (start, end time.Time) {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	// Go: Monday=1, Tuesday=2, ..., Sunday=7
	daysFromMonday := int(t.Weekday()) - 1
	if daysFromMonday < 0 {
		daysFromMonday = 6 // Sunday
	}
	start = t.AddDate(0, 0, -daysFromMonday)
	end = start.AddDate(0, 0, 6)
	return start, end
}

// HasTag returns true if the asset has a tag with the given value (e.g. kiosk.TagSkip).
func (a *DisplayAsset) HasTag(tagValue string) bool {
	for _, t := range a.Tags {
		if t.Value == tagValue || t.Name == tagValue {
			return true
		}
	}
	return false
}
