package grpc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"time"

	"raqimetry-image/internal/repository"
	"raqimetry-image/internal/service"
	"raqimetry-image/model/constant"
	"raqimetry-image/model/dto"
	imagev1 "raqimetry-image/proto/image/v1"

	"go.uber.org/fx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ImageGRPCHandler struct {
	imagev1.UnimplementedImageServiceServer
	svc service.FileService
}

func NewImageGRPCHandler(svc service.FileService) *ImageGRPCHandler {
	return &ImageGRPCHandler{svc: svc}
}

func (h *ImageGRPCHandler) UploadFile(stream imagev1.ImageService_UploadFileServer) error {
	var meta *imagev1.FileUploadMeta
	var buf bytes.Buffer

	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return status.Errorf(codes.Internal, "gagal menerima stream upload: %v", err)
		}

		switch payload := req.Data.(type) {
		case *imagev1.UploadFileRequest_Meta:
			meta = payload.Meta
		case *imagev1.UploadFileRequest_Chunk:
			if buf.Len()+len(payload.Chunk) > constant.MAX_UPLOAD_SIZE {
				return status.Error(codes.InvalidArgument, "ukuran file melebihi batas 20MB")
			}
			_, _ = buf.Write(payload.Chunk)
		}
	}

	if meta == nil {
		return status.Error(codes.InvalidArgument, "metadata upload wajib dikirim terlebih dahulu")
	}

	var uploadedBy *string
	if meta.UploadedBy != "" {
		uploadedBy = &meta.UploadedBy
	}

	record, err := h.svc.Upload(
		stream.Context(),
		meta.OriginalName,
		meta.MimeType,
		meta.FileType,
		meta.IsPublic,
		uploadedBy,
		buf.Bytes(),
	)
	if err != nil {
		return status.Errorf(codes.Internal, "upload gagal: %v", err)
	}

	return stream.SendAndClose(&imagev1.UploadFileResponse{
		File: toProtoMeta(record),
	})
}

func (h *ImageGRPCHandler) DownloadFile(req *imagev1.DownloadFileRequest, stream imagev1.ImageService_DownloadFileServer) error {
	if req.Id == "" {
		return status.Error(codes.InvalidArgument, "id file wajib diisi")
	}

	meta, body, err := h.svc.Download(stream.Context(), req.Id)
	if err != nil {
		if errors.Is(err, repository.ErrFileNotFound) {
			return status.Error(codes.NotFound, "file tidak ditemukan")
		}
		return status.Errorf(codes.Internal, "download gagal: %v", err)
	}
	defer body.Close()

	// Kirim metadata terlebih dahulu
	if err := stream.Send(&imagev1.DownloadFileResponse{
		Data: &imagev1.DownloadFileResponse_Meta{
			Meta: toProtoMeta(meta),
		},
	}); err != nil {
		return err
	}

	// Stream bytes per chunk
	buf := make([]byte, constant.GRPC_CHUNK_SIZE)
	for {
		n, readErr := body.Read(buf)
		if n > 0 {
			if err := stream.Send(&imagev1.DownloadFileResponse{
				Data: &imagev1.DownloadFileResponse_Chunk{
					Chunk: buf[:n],
				},
			}); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return status.Errorf(codes.Internal, "gagal membaca stream file: %v", readErr)
		}
	}

	return nil
}

func (h *ImageGRPCHandler) GetFileMetadata(ctx context.Context, req *imagev1.GetFileMetadataRequest) (*imagev1.FileMetadata, error) {
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id file wajib diisi")
	}
	meta, err := h.svc.GetMetadata(ctx, req.Id)
	if err != nil {
		if errors.Is(err, repository.ErrFileNotFound) {
			return nil, status.Error(codes.NotFound, "file tidak ditemukan")
		}
		return nil, status.Errorf(codes.Internal, "gagal mengambil metadata: %v", err)
	}
	return toProtoMeta(meta), nil
}

func (h *ImageGRPCHandler) CheckFileExists(ctx context.Context, req *imagev1.CheckFileExistsRequest) (*imagev1.CheckFileExistsResponse, error) {
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id file wajib diisi")
	}
	exists, err := h.svc.Exists(ctx, req.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "gagal mengecek file: %v", err)
	}
	return &imagev1.CheckFileExistsResponse{Exists: exists}, nil
}

func (h *ImageGRPCHandler) DeleteFile(ctx context.Context, req *imagev1.DeleteFileRequest) (*imagev1.DeleteFileResponse, error) {
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "id file wajib diisi")
	}
	if err := h.svc.Delete(ctx, req.Id); err != nil {
		if errors.Is(err, repository.ErrFileNotFound) {
			return nil, status.Error(codes.NotFound, "file tidak ditemukan")
		}
		return nil, status.Errorf(codes.Internal, "gagal menghapus file: %v", err)
	}
	return &imagev1.DeleteFileResponse{
		Success: true,
		Message: "file berhasil dihapus",
	}, nil
}

func toProtoMeta(f *dto.FileRecord) *imagev1.FileMetadata {
	uploadedBy := ""
	if f.UploadedBy != nil {
		uploadedBy = *f.UploadedBy
	}
	return &imagev1.FileMetadata{
		Id:           f.ID,
		Bucket:       f.Bucket,
		ObjectKey:    f.ObjectKey,
		OriginalName: f.OriginalName,
		MimeType:     f.MimeType,
		FileType:     f.FileType,
		SizeBytes:    f.SizeBytes,
		IsPublic:     f.IsPublic,
		UploadedBy:   uploadedBy,
		CreatedAt:    f.CreatedAt.Format(time.RFC3339),
	}
}

var Module = fx.Module("grpc_handler", fx.Provide(NewImageGRPCHandler))