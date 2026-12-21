package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/GunarsK-portfolio/files-api/internal/repository"
	"github.com/gin-gonic/gin"
	"github.com/minio/minio-go/v7"
	"gorm.io/gorm"
)

// =============================================================================
// Download File Tests
// =============================================================================

func TestDownloadFile_InvalidFileType(t *testing.T) {
	mockRepo := &mockRepository{}
	cfg := createTestConfig()
	handler := New(mockRepo, nil, cfg, &mockActionLogRepo{})

	router := setupTestRouter()
	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	w := performRequest(router, http.MethodGet, "/api/v1/files/invalid-type/abc123.png")

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestDownloadFile_FileNotInDatabase(t *testing.T) {
	mockRepo := &mockRepository{
		getFileByKeyFunc: func(_ context.Context, _, _ string) (*repository.StorageFile, error) {
			return nil, gorm.ErrRecordNotFound
		},
	}
	cfg := createTestConfig()
	handler := New(mockRepo, nil, cfg, &mockActionLogRepo{})

	router := setupTestRouter()
	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	w := performRequest(router, http.MethodGet, "/api/v1/files/portfolio-image/nonexistent.png")

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestDownloadFile_DatabaseError(t *testing.T) {
	mockRepo := &mockRepository{
		getFileByKeyFunc: func(_ context.Context, _, _ string) (*repository.StorageFile, error) {
			return nil, errors.New("database connection error")
		},
	}
	cfg := createTestConfig()
	handler := New(mockRepo, nil, cfg, &mockActionLogRepo{})

	router := setupTestRouter()
	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	w := performRequest(router, http.MethodGet, "/api/v1/files/portfolio-image/test.png")

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, w.Code)
	}
}

func TestDownloadFile_StorageGetObjectError(t *testing.T) {
	testFile := createTestFile()

	mockRepo := &mockRepository{
		getFileByKeyFunc: func(_ context.Context, _, _ string) (*repository.StorageFile, error) {
			return testFile, nil
		},
	}

	mockStore := &mockStorage{
		getObjectFunc: func(_ context.Context, _, _ string) (*minio.Object, error) {
			return nil, errors.New("storage unavailable")
		},
	}

	cfg := createTestConfig()
	handler := New(mockRepo, mockStore, cfg, &mockActionLogRepo{})

	router := setupTestRouter()
	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	w := performRequest(router, http.MethodGet, "/api/v1/files/portfolio-image/"+testFileKey)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}

	if !strings.Contains(w.Body.String(), "file not found in storage") {
		t.Errorf("expected 'file not found in storage' error, got %s", w.Body.String())
	}
}

func TestDownloadFile_TypeMismatch(t *testing.T) {
	mockRepo := &mockRepository{
		getFileByKeyFunc: func(_ context.Context, _, _ string) (*repository.StorageFile, error) {
			return createTestFile(), nil
		},
	}

	mockStore := &mockStorage{
		getObjectFunc: func(_ context.Context, _, _ string) (*minio.Object, error) {
			t.Error("storage should not be read for a file requested under another type")
			return nil, errors.New("unexpected read")
		},
	}

	cfg := createTestConfig()
	handler := New(mockRepo, mockStore, cfg, &mockActionLogRepo{})

	router := setupTestRouter()
	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	w := performRequest(router, http.MethodGet, "/api/v1/files/miniature-image/"+testFileKey)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestDownloadFile_PathTraversalAttempt(t *testing.T) {
	// Test that path traversal attempts are rejected with appropriate error codes.
	// Defense-in-depth: even though keys containing ".." pass to repository,
	// they won't match any database records since keys are server-generated UUIDs.
	mockRepo := &mockRepository{
		getFileByKeyFunc: func(_ context.Context, _, _ string) (*repository.StorageFile, error) {
			// Any traversal attempt won't match a valid UUID key in the database
			return nil, gorm.ErrRecordNotFound
		},
	}
	cfg := createTestConfig()
	handler := New(mockRepo, nil, cfg, &mockActionLogRepo{})

	router := setupTestRouter()
	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	// Test path traversal attempts - these should be rejected (400 or 404)
	traversalPaths := []string{
		"/api/v1/files/portfolio-image/../../../etc/passwd",
		"/api/v1/files/portfolio-image/test/../../../secret.txt",
		"/api/v1/files/portfolio-image/..%2F..%2Fetc%2Fpasswd",
	}

	for _, path := range traversalPaths {
		w := performRequest(router, http.MethodGet, path)
		// Should return 400 (bad request) or 404 (not found), not 200
		if w.Code != http.StatusBadRequest && w.Code != http.StatusNotFound {
			t.Errorf("path traversal attempt should be blocked: %s returned %d", path, w.Code)
		}
	}
}

func TestDownloadFile_ContextPropagation(t *testing.T) {
	var capturedCtx context.Context

	mockRepo := &mockRepository{
		getFileByKeyFunc: func(ctx context.Context, _, _ string) (*repository.StorageFile, error) {
			capturedCtx = ctx
			return nil, gorm.ErrRecordNotFound
		},
	}

	cfg := createTestConfig()
	handler := New(mockRepo, nil, cfg, &mockActionLogRepo{})

	router := setupTestRouter()

	// Add middleware that injects a sentinel value into the context
	router.Use(func(c *gin.Context) {
		ctx := context.WithValue(c.Request.Context(), ctxKey{}, "test-marker")
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})

	router.GET("/api/v1/files/:fileType/*key", handler.DownloadFile)

	w := performRequest(router, http.MethodGet, "/api/v1/files/portfolio-image/test.png")

	// Should be 404 due to record not found
	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}

	if capturedCtx == nil {
		t.Error("expected context to be propagated to repository")
	}

	// Verify the sentinel value was propagated through
	if capturedCtx.Value(ctxKey{}) != "test-marker" {
		t.Error("context sentinel value was not propagated to repository")
	}
}
