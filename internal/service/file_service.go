package service

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"raqimetry-image/internal/repository"
	"raqimetry-image/internal/storage"
	"raqimetry-image/model/constant"
	"raqimetry-image/model/dto"

	"github.com/google/uuid"
	"go.uber.org/fx"
)

type FileService interface {
	Upload(ctx context.Context, originalName, mimeType, fileType string, isPublic bool, uploadedBy *string, data []byte) (*dto.FileRecord, error)
	Download(ctx context.Context, id string) (*dto.FileRecord, io.ReadCloser, error)
	GetMetadata(ctx context.Context, id string) (*dto.FileRecord, error)
	Exists(ctx context.Context, id string) (bool, error)
	Delete(ctx context.Context, id string) error
}

type fileService struct {
	repo repository.FileRepository
	s3   *storage.S3Storage
}

func NewFileService(repo repository.FileRepository, s3 *storage.S3Storage) FileService {
	return &fileService{
		repo: repo,
		s3:   s3,
	}
}

func (s *fileService) Upload(ctx context.Context, originalName, mimeType, fileType string, isPublic bool, uploadedBy *string, data []byte) (*dto.FileRecord, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("file kosong")
	}
	if len(data) > constant.MAX_UPLOAD_SIZE {
		return nil, fmt.Errorf("ukuran file melebihi batas maksimal 20MB")
	}

	if fileType == "" {
		if strings.HasPrefix(mimeType, "image/") {
			fileType = constant.FILE_TYPE_IMAGE
		} else if mimeType == "application/pdf" {
			fileType = constant.FILE_TYPE_DOCUMENT_PDF
		} else {
			fileType = "other"
		}
	}

	id := uuid.NewString()
	ext := filepath.Ext(originalName)
	objectKey := fmt.Sprintf("%s/%s%s", fileType, id, ext)

	if err := s.s3.PutObject(ctx, objectKey, mimeType, bytes.NewReader(data), int64(len(data))); err != nil {
		return nil, fmt.Errorf("gagal upload ke VersityGW: %w", err)
	}

	record := &dto.FileRecord{
		ID:           id,
		Bucket:       s.s3.Bucket,
		ObjectKey:    objectKey,
		OriginalName: originalName,
		MimeType:     mimeType,
		FileType:     fileType,
		SizeBytes:    int64(len(data)),
		IsPublic:     isPublic,
		UploadedBy:   uploadedBy,
	}

	if err := s.repo.Create(ctx, record); err != nil {
		_ = s.s3.DeleteObject(ctx, objectKey)
		return nil, fmt.Errorf("gagal menyimpan metadata ke database: %w", err)
	}

	return record, nil
}

func (s *fileService) Download(ctx context.Context, id string) (*dto.FileRecord, io.ReadCloser, error) {
	meta, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	stream, err := s.s3.GetObject(ctx, meta.ObjectKey)
	if err != nil {
		return nil, nil, err
	}
	return meta, stream, nil
}

func (s *fileService) GetMetadata(ctx context.Context, id string) (*dto.FileRecord, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *fileService) Exists(ctx context.Context, id string) (bool, error) {
	return s.repo.Exists(ctx, id)
}

func (s *fileService) Delete(ctx context.Context, id string) error {
	meta, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.s3.DeleteObject(ctx, meta.ObjectKey); err != nil {
		return fmt.Errorf("gagal menghapus object dari VersityGW: %w", err)
	}
	return s.repo.Delete(ctx, id)
}

var Module = fx.Module("service", fx.Provide(NewFileService))