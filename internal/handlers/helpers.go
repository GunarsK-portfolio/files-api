package handlers

import "fmt"

// fileTypeToBucket returns the configured bucket for a known fileType
func (h *Handler) fileTypeToBucket(fileType string) (string, error) {
	switch fileType {
	case "portfolio-image", "miniature-image", "document":
		return h.cfg.Bucket, nil
	default:
		return "", fmt.Errorf("invalid fileType: must be portfolio-image, miniature-image, or document")
	}
}
