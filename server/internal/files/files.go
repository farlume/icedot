// Package files stores user uploads and bot deliverables on disk.
package files

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/nightlume/icedot/server/internal/store"
)

// MaxSize caps uploaded images (they are sent to the model inline).
const MaxSize = 10 << 20

// MaxUpload caps other uploaded files (documents, archives, data…).
const MaxUpload = 50 << 20

// MaxDeliverable caps files a bot hands over (videos can be large).
const MaxDeliverable = 100 << 20

var (
	ErrUnsupported = errors.New("unsupported media type")
	ErrBadName     = errors.New("invalid file name")
)

var imageExts = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// Text-like extensions a bot may deliver, with the media type we serve.
var textTypes = map[string]string{
	".md": "text/markdown", ".markdown": "text/markdown", ".txt": "text/plain", ".csv": "text/csv",
	".tsv": "text/tab-separated-values", ".json": "application/json", ".yaml": "application/yaml",
	".yml": "application/yaml", ".xml": "application/xml", ".html": "text/html", ".css": "text/css",
	".svg": "image/svg+xml", ".log": "text/plain", ".ini": "text/plain", ".toml": "application/toml",
	".sql": "application/sql", ".js": "text/javascript", ".ts": "text/plain", ".py": "text/x-python",
	".go": "text/x-go", ".kt": "text/plain", ".java": "text/x-java", ".swift": "text/plain",
	".c": "text/x-c", ".h": "text/x-c", ".cpp": "text/x-c++", ".rs": "text/plain", ".sh": "text/x-shellscript",
}

type Service struct {
	Dir   string
	Store *store.Store
}

// Save stores a user-uploaded image. The type is sniffed, never trusted.
func (s *Service) Save(ctx context.Context, userID, name string, data []byte) (*store.File, error) {
	mt := http.DetectContentType(data)
	ext, ok := imageExts[mt]
	if !ok {
		return nil, ErrUnsupported
	}
	f := &store.File{ID: store.NewFileID(), UserID: userID, Name: cleanName(name), Mime: mt, Size: int64(len(data))}
	if f.Name == "" {
		f.Name = f.ID + ext
	} else if e := strings.ToLower(filepath.Ext(f.Name)); e != ext && !(ext == ".jpg" && e == ".jpeg") {
		f.Name = strings.TrimSuffix(f.Name, filepath.Ext(f.Name)) + ext
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		f.Width, f.Height = cfg.Width, cfg.Height
	}
	return f, s.write(ctx, f, ext, data)
}

// SaveUpload stores a file the user sends: images as with Save, anything
// else as an opaque file the bot reads in its workspace. The type comes from
// the extension (or text sniffing) and only decides how downloads are served:
// non-images are always served as attachments.
func (s *Service) SaveUpload(ctx context.Context, userID, name string, data []byte) (*store.File, error) {
	if mt := http.DetectContentType(data); imageExts[mt] != "" {
		if len(data) > MaxSize {
			return nil, ErrTooLarge
		}
		return s.Save(ctx, userID, name, data)
	}
	if len(data) > MaxUpload {
		return nil, ErrTooLarge
	}
	name = cleanName(name)
	ext := strings.ToLower(filepath.Ext(name))
	if !safeExt(ext) {
		ext = ""
	}
	mt := "application/octet-stream"
	if t, ok := textTypes[ext]; ok && utf8.Valid(data) {
		mt = t
	} else if bt, ok := binaryTypes[ext]; ok {
		mt = bt.mime
	} else if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
		mt = "text/plain"
	}
	f := &store.File{ID: store.NewFileID(), UserID: userID, Name: name, Mime: mt, Size: int64(len(data))}
	if f.Name == "" {
		f.Name = f.ID + ext
	}
	diskExt := ext
	if diskExt == "" {
		diskExt = ".bin"
	}
	return f, s.write(ctx, f, diskExt, data)
}

// ErrTooLarge is returned for uploads over the limits.
var ErrTooLarge = errors.New("file too large")

// safeExt allows short alphanumeric extensions on disk.
func safeExt(ext string) bool {
	if len(ext) < 2 || len(ext) > 11 {
		return false
	}
	for _, c := range ext[1:] {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// IsImage reports whether an attachment is an image the model can see.
func IsImage(mime string) bool { return imageExts[mime] != "" }

// SaveDeliverable stores a file produced by a bot. Images are sniffed; other
// files must be UTF-8 text or a known document type with a known extension.
func (s *Service) SaveDeliverable(ctx context.Context, userID, name string, data []byte) (*store.File, error) {
	if len(data) > MaxDeliverable {
		return nil, errors.New("file too large")
	}
	name = cleanName(name)
	if mt := http.DetectContentType(data); imageExts[mt] != "" {
		return s.Save(ctx, userID, name, data)
	}
	if name == "" {
		return nil, ErrBadName
	}
	ext := strings.ToLower(filepath.Ext(name))
	mt, ok := textTypes[ext]
	if ok && !utf8.Valid(data) {
		return nil, ErrUnsupported
	}
	if !ok {
		// Binary documents, accepted only when the content matches the extension.
		bt, known := binaryTypes[ext]
		if !known || !matchMagic(data, bt.magic) {
			return nil, ErrUnsupported
		}
		mt = bt.mime
	}
	f := &store.File{ID: store.NewFileID(), UserID: userID, Name: name, Mime: mt, Size: int64(len(data))}
	return f, s.write(ctx, f, ext, data)
}

// SaveFromDevice stores a file Claude Code hands over from the user's own
// computer. It is the user's file, so any type goes; what SaveDeliverable
// does not know is kept as an opaque download.
func (s *Service) SaveFromDevice(ctx context.Context, userID, name string, data []byte) (*store.File, error) {
	f, err := s.SaveDeliverable(ctx, userID, name, data)
	if !errors.Is(err, ErrUnsupported) {
		return f, err
	}
	name = cleanName(name)
	ext := strings.ToLower(filepath.Ext(name))
	if !safeExt(ext) {
		ext = ".bin"
	}
	mt := "application/octet-stream"
	if ext == ".apk" {
		mt = "application/vnd.android.package-archive"
	}
	f = &store.File{ID: store.NewFileID(), UserID: userID, Name: name, Mime: mt, Size: int64(len(data))}
	return f, s.write(ctx, f, ext, data)
}

func (s *Service) write(ctx context.Context, f *store.File, ext string, data []byte) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	// The on-disk name is derived from the id only; the display name never
	// touches the filesystem.
	f.Path = filepath.Join(s.Dir, f.ID+ext)
	if err := os.WriteFile(f.Path, data, 0o644); err != nil {
		return err
	}
	if err := s.Store.InsertFile(ctx, f); err != nil {
		os.Remove(f.Path)
		return err
	}
	return nil
}

// cleanName keeps a display-safe base name (no paths or control characters).
func cleanName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == "/" {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' {
			return -1
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 120 {
		ext := filepath.Ext(name)
		name = string(r[:120-len([]rune(ext))]) + ext
	}
	return name
}

// IsInline reports whether a type is safe to display inline in a browser.
// Everything else (notably HTML and SVG) is served as an attachment.
func IsInline(mt string) bool {
	return imageExts[mt] != ""
}

// Disposition builds a Content-Disposition header for a download.
func Disposition(f *store.File) string {
	kind := "attachment"
	if IsInline(f.Mime) {
		kind = "inline"
	}
	return mime.FormatMediaType(kind, map[string]string{"filename": f.Name})
}

// DataURL loads a stored file as a data: URL for the model.
func (s *Service) DataURL(f *store.File) (string, error) {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return "", err
	}
	return "data:" + f.Mime + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

var binaryTypes = map[string]struct{ mime, magic string }{
	".pdf":  {"application/pdf", "%PDF-"},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", "PK\x03\x04"},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "PK\x03\x04"},
	".pptx": {"application/vnd.openxmlformats-officedocument.presentationml.presentation", "PK\x03\x04"},
	".zip":  {"application/zip", "PK\x03\x04"},
	// "?" matches any byte (ISO media files start with a box size).
	".mp4":  {"video/mp4", "????ftyp"},
	".mov":  {"video/quicktime", "????ftyp"},
	".m4a":  {"audio/mp4", "????ftyp"},
	".webm": {"video/webm", "\x1a\x45\xdf\xa3"},
	".mp3":  {"audio/mpeg", ""},
	".wav":  {"audio/wav", "RIFF"},
}

func matchMagic(data []byte, magic string) bool {
	if magic == "" { // mp3: ID3 tag or a frame sync
		return bytes.HasPrefix(data, []byte("ID3")) || len(data) > 1 && data[0] == 0xff && data[1]&0xe0 == 0xe0
	}
	if len(data) < len(magic) {
		return false
	}
	for i := 0; i < len(magic); i++ {
		if magic[i] != '?' && data[i] != magic[i] {
			return false
		}
	}
	return true
}
