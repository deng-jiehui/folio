package post

import "errors"

// 业务错误。handler 按它们决定 HTTP 状态码，错误信息直接返回给客户端。
var (
	ErrPostNotFound       = errors.New("post not found")
	ErrNotAuthor          = errors.New("only the author can modify this post")
	ErrUnsupportedUpload  = errors.New("unsupported upload kind or content type")
	ErrObjectKeyMismatch  = errors.New("invalid upload key for this post or file type")
	ErrContentNotUploaded = errors.New("content object not found, upload it first")
	ErrContentTooLarge    = errors.New("content exceeds 1 MiB")
	ErrNotReadyToPublish  = errors.New("title and content are required before publishing")
	ErrEditConflict       = errors.New("edit version changed or no pending edit; reload the edit")
	ErrTrashConflict      = errors.New("post state changed; refresh the trash list and try again")
	ErrInvalidVisibility  = errors.New("choose public or private when publishing or updating a published post")
	ErrMixedVisibility    = errors.New("change visibility separately from editing a published post")
	ErrEmptyDraftUpdate   = errors.New("provide at least one draft field")
	ErrInvalidImage       = errors.New("expected a JPEG, PNG or WebP image of at most 8 MiB")
)
