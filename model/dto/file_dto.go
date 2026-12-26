package dto

import "time"

type FileRecord struct {
	ID           string    `json:"id"`
	Bucket       string    `json:"bucket"`
	ObjectKey    string    `json:"object_key"`
	OriginalName string    `json:"original_name"`
	MimeType     string    `json:"mime_type"`
	FileType     string    `json:"file_type"`
	SizeBytes    int64     `json:"size_bytes"`
	IsPublic     bool      `json:"is_public"`
	UploadedBy   *string   `json:"uploaded_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}