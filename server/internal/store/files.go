package store

import (
	"context"
	"database/sql"
	"errors"

	"icedot.local/server/internal/ids"
)

type File struct {
	ID     string
	UserID string
	Name   string
	Mime   string
	Path   string
	Size   int64
	Width  int
	Height int
}

func (f *File) Attachment() Attachment {
	return Attachment{ID: f.ID, Name: f.Name, Mime: f.Mime, Size: f.Size, URL: "/api/files/" + f.ID, Width: f.Width, Height: f.Height}
}

// NewFileID reserves an id so the caller can name the file on disk first.
func NewFileID() string { return ids.New("f") }

func (s *Store) InsertFile(ctx context.Context, f *File) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO files(id,user_id,name,mime,path,size,width,height,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		f.ID, f.UserID, f.Name, f.Mime, f.Path, f.Size, f.Width, f.Height, now())
	return err
}

// File returns a file owned by userID, or ErrNotFound.
func (s *Store) File(ctx context.Context, userID, id string) (*File, error) {
	var f File
	err := s.db.QueryRowContext(ctx, `SELECT id,user_id,name,mime,path,size,width,height FROM files WHERE id=? AND user_id=?`, id, userID).
		Scan(&f.ID, &f.UserID, &f.Name, &f.Mime, &f.Path, &f.Size, &f.Width, &f.Height)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &f, err
}
