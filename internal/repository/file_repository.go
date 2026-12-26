package repository

import (
	"context"
	"errors"

	"raqimetry-image/model/dto"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

var ErrFileNotFound = errors.New("file metadata not found")

type FileRepository interface {
	Create(ctx context.Context, f *dto.FileRecord) error
	GetByID(ctx context.Context, id string) (*dto.FileRecord, error)
	Exists(ctx context.Context, id string) (bool, error)
	Delete(ctx context.Context, id string) error
}

type fileRepository struct {
	pool *pgxpool.Pool
}

func NewFileRepository(pool *pgxpool.Pool) FileRepository {
	return &fileRepository{pool: pool}
}

func (r *fileRepository) Create(ctx context.Context, f *dto.FileRecord) error {
	query := `
		INSERT INTO media.files (
			id, bucket, object_key, original_name, mime_type, file_type, size_bytes, is_public, uploaded_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING created_at
	`
	return r.pool.QueryRow(ctx, query,
		f.ID, f.Bucket, f.ObjectKey, f.OriginalName, f.MimeType, f.FileType, f.SizeBytes, f.IsPublic, f.UploadedBy,
	).Scan(&f.CreatedAt)
}

func (r *fileRepository) GetByID(ctx context.Context, id string) (*dto.FileRecord, error) {
	query := `
		SELECT id, bucket, object_key, original_name, mime_type, file_type, size_bytes, is_public, uploaded_by, created_at
		FROM media.files
		WHERE id = $1
	`
	var f dto.FileRecord
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&f.ID, &f.Bucket, &f.ObjectKey, &f.OriginalName, &f.MimeType, &f.FileType, &f.SizeBytes, &f.IsPublic, &f.UploadedBy, &f.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFileNotFound
		}
		return nil, err
	}
	return &f, nil
}

func (r *fileRepository) Exists(ctx context.Context, id string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM media.files WHERE id = $1)`
	var exists bool
	if err := r.pool.QueryRow(ctx, query, id).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *fileRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM media.files WHERE id = $1`
	cmd, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ErrFileNotFound
	}
	return nil
}

var Module = fx.Module("repository", fx.Provide(NewFileRepository))