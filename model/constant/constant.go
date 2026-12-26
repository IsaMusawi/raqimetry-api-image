package constant

const (
	APP_NAME           = "raqimetry-image"
	ERR_MESSAGE_RESULT = "Internal Server Error"
	PANIC_TITLE        = "[PANIC RECOVERY]"

	FILE_TYPE_IMAGE        = "image"
	FILE_TYPE_DOCUMENT_PDF = "document_pdf"

	GRPC_CHUNK_SIZE = 32 * 1024 // 32 KB per chunk
	MAX_UPLOAD_SIZE = 20 * 1024 * 1024 // 20 MB
)