package message

import (
	"errors"
	"fmt"
)

const (
	// MaxAttachmentSize is the largest attachment, in bytes, a prompt may
	// carry.
	MaxAttachmentSize = 5 << 20
	// MaxAttachments is the most attachments one prompt may carry.
	MaxAttachments = 10
)

// ErrAttachmentsRefused means a prompt's attachments exceed
// MaxAttachments or MaxAttachmentSize.
var (
	ErrAttachmentsRefused = errors.New("attachments refused")
)

// ValidateAttachments reports whether a prompt may carry attachments.
func ValidateAttachments(attachments []Attachment) error {
	if len(attachments) > MaxAttachments {
		return fmt.Errorf("%w: %d attachments; the limit is %d", ErrAttachmentsRefused, len(attachments), MaxAttachments)
	}
	for _, a := range attachments {
		if len(a.Content) > MaxAttachmentSize {
			return fmt.Errorf("%w: %s is %d bytes; the limit is %d", ErrAttachmentsRefused, a.FileName, len(a.Content), MaxAttachmentSize)
		}
	}
	return nil
}

type (
	PromptHistoryEntry struct {
		Text  string `json:"text"`
		Shell bool   `json:"shell"`
	}
)

type (
	partType string
)

const (
	reasoningType       partType = "reasoning"
	textType            partType = "text"
	imageURLType        partType = "image_url"
	binaryType          partType = "binary"
	referencedImageType partType = "referenced_image"
	toolCallType        partType = "tool_call"
	toolResultType      partType = "tool_result"
	finishType          partType = "finish"
	shellCommandType    partType = "shell_command"
	subagentNoteType    partType = "subagent_note"
	contextNoteType     partType = "context_note"
)
