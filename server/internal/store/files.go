package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/nightlume/icedot/server/internal/ids"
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

// CleanupOrphanedFiles deletes file rows older than olderThan that are no longer
// referenced by any message attachment, returning their disk paths for removal.
func (s *Store) CleanupOrphanedFiles(ctx context.Context, olderThan time.Duration) ([]string, error) {
	cutoff := time.Now().UTC().Add(-olderThan).Format(time.RFC3339Nano)
	rows, err := s.db.QueryContext(ctx, `SELECT f.id, f.path FROM files f
		WHERE f.created_at < ?
		  AND NOT EXISTS (
			SELECT 1 FROM messages m
			WHERE m.attachments != '[]' AND instr(m.attachments, f.id) > 0
		  )
		LIMIT 200`, cutoff)
	if err != nil {
		return nil, err
	}
	type pair struct{ id, path string }
	var doomed []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.path); err != nil {
			rows.Close()
			return nil, err
		}
		doomed = append(doomed, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range doomed {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE id=?`, p.id); err == nil {
			paths = append(paths, p.path)
		}
	}
	return paths, nil
}
