package handlers

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/GunarsK-portfolio/portfolio-common/audit"
	commonHandlers "github.com/GunarsK-portfolio/portfolio-common/handlers"
	"github.com/GunarsK-portfolio/portfolio-common/logger"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// UploadFile godoc
// @Summary Upload file to S3
// @Description Upload file to MinIO/S3 and create database record
// @Tags files
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "File to upload"
// @Param fileType formData string true "File type: portfolio-image, miniature-image"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]string
// @Failure 401 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Security BearerAuth
// @Router /files [post]
func (h *Handler) UploadFile(c *gin.Context) {
	// Get file from form
	file, err := c.FormFile("file")
	if err != nil {
		commonHandlers.RespondError(c, http.StatusBadRequest, "file is required")
		return
	}

	// Get required fileType parameter
	fileType := c.PostForm("fileType")
	if fileType == "" {
		commonHandlers.RespondError(c, http.StatusBadRequest, "fileType is required ("+fileTypeList+")")
		return
	}

	// Validate file size
	if file.Size > h.cfg.MaxFileSize {
		commonHandlers.RespondError(c, http.StatusBadRequest, fmt.Sprintf("file too large (max %d bytes)", h.cfg.MaxFileSize))
		return
	}

	// Open file
	src, err := file.Open()
	if err != nil {
		commonHandlers.LogAndRespondError(c, http.StatusInternalServerError, err, "failed to open file")
		return
	}
	defer src.Close()

	// Validate file type
	contentType, err := detectContentType(src)
	if err != nil {
		commonHandlers.LogAndRespondError(c, http.StatusInternalServerError, err, "failed to read file")
		return
	}
	if !h.isAllowedContentType(contentType) {
		commonHandlers.RespondError(c, http.StatusBadRequest, "invalid file type")
		return
	}

	if err := checkUpload(fileType, contentType); err != nil {
		commonHandlers.RespondError(c, http.StatusBadRequest, err.Error())
		return
	}
	bucket := h.cfg.Bucket

	// Generate unique key
	ext := filepath.Ext(file.Filename)
	key := fmt.Sprintf("%s%s", uuid.New().String(), ext)

	// Upload to S3
	if err := h.storage.PutObject(c.Request.Context(), bucket, key, src, file.Size, contentType); err != nil {
		commonHandlers.LogAndRespondError(c, http.StatusInternalServerError, err, "failed to upload file")
		return
	}

	// Create database record
	fileRecord, err := h.repo.CreateFile(c.Request.Context(), bucket, key, file.Filename, fileType, file.Size, contentType)
	if err != nil {
		// Cleanup S3 file if DB insert fails
		if cleanupErr := h.storage.DeleteObject(c.Request.Context(), bucket, key); cleanupErr != nil {
			logger.GetLogger(c).Error("Failed to cleanup S3 file after database error",
				"error", cleanupErr,
				"bucket", bucket,
				"key", key,
				"original_error", err,
			)
		}
		commonHandlers.LogAndRespondError(c, http.StatusInternalServerError, err, "failed to create file record")
		return
	}

	// Log file upload
	resourceType := audit.ResourceTypeFile
	source := "files-api"
	_ = audit.LogFromContext(c, h.actionLogRepo, audit.ActionFileUpload, &resourceType, &fileRecord.ID, &source, map[string]interface{}{
		"filename":  fileRecord.FileName,
		"file_type": fileType,
		"size":      fileRecord.FileSize,
		"mime_type": fileRecord.MimeType,
	})

	// Return file info
	c.JSON(http.StatusOK, gin.H{
		"id":       fileRecord.ID,
		"fileName": fileRecord.FileName,
		"fileSize": fileRecord.FileSize,
		"mimeType": fileRecord.MimeType,
		"url":      fmt.Sprintf("/api/v1/files/%s/%s", fileType, key),
		"fileType": fileType,
	})
}

// detectContentType reads the type from the file's first bytes, since the client's header can claim any, and rewinds
func detectContentType(src io.ReadSeeker) (string, error) {
	head, err := io.ReadAll(io.LimitReader(src, 512))
	if err != nil {
		return "", fmt.Errorf("failed to read file header: %w", err)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("failed to rewind file: %w", err)
	}
	return http.DetectContentType(head), nil
}

func (h *Handler) isAllowedContentType(contentType string) bool {
	for _, ct := range h.cfg.AllowedFileTypes {
		if strings.HasPrefix(contentType, ct) {
			return true
		}
	}
	return false
}

// checkUpload rejects an unknown fileType or content that is not an image
func checkUpload(fileType, contentType string) error {
	if err := checkFileType(fileType); err != nil {
		return err
	}
	if !strings.HasPrefix(contentType, "image/") {
		return fmt.Errorf("%s requires image content type", fileType)
	}
	return nil
}
