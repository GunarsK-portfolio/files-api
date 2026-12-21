package handlers

import (
	"strings"
	"testing"
)

// =============================================================================
// Constructor Tests
// =============================================================================

func TestNew_ReturnsHandler(t *testing.T) {
	mockRepo := &mockRepository{}
	cfg := createTestConfig()
	actionLogRepo := &mockActionLogRepo{}

	handler := New(mockRepo, nil, cfg, actionLogRepo)

	if handler == nil {
		t.Fatal("expected handler to not be nil")
	}
	if handler.repo == nil {
		t.Error("expected repo to be set")
	}
	if handler.cfg == nil {
		t.Error("expected cfg to be set")
	}
	if handler.actionLogRepo == nil {
		t.Error("expected actionLogRepo to be set")
	}
}

// =============================================================================
// File Type Tests
// =============================================================================

func TestCheckFileType_Invalid(t *testing.T) {
	err := checkFileType("invalid-type")
	if err == nil {
		t.Fatal("expected error for invalid file type")
	}
	if !strings.Contains(err.Error(), "invalid fileType") {
		t.Errorf("expected 'invalid fileType' error, got %v", err)
	}
}

// =============================================================================
// Content Type Validation Tests
// =============================================================================

func TestIsAllowedContentType_ValidImage(t *testing.T) {
	cfg := createTestConfig()
	handler := New(&mockRepository{}, nil, cfg, &mockActionLogRepo{})

	testCases := []struct {
		contentType string
		expected    bool
	}{
		{"image/png", true},
		{"image/jpeg", true},
		{"image/gif", true},
		{"application/pdf", true},
		{"text/plain", false},
		{"application/json", false},
		{"video/mp4", false},
	}

	for _, tc := range testCases {
		t.Run(tc.contentType, func(t *testing.T) {
			result := handler.isAllowedContentType(tc.contentType)
			if result != tc.expected {
				t.Errorf("isAllowedContentType(%s) = %v, want %v", tc.contentType, result, tc.expected)
			}
		})
	}
}

// =============================================================================
// Check Upload Tests
// =============================================================================

func TestCheckUpload_Combinations(t *testing.T) {
	testCases := []struct {
		fileType    string
		contentType string
		wantErr     bool
	}{
		{"portfolio-image", "image/png", false},
		{"portfolio-image", "image/jpeg", false},
		{"miniature-image", "image/png", false},
		{"miniature-image", "image/gif", false},
		// Invalid combinations
		{"portfolio-image", "application/pdf", true},
		{"miniature-image", "text/plain", true},
		{"document", "application/pdf", true},
	}

	for _, tc := range testCases {
		name := tc.fileType + "_" + tc.contentType
		t.Run(name, func(t *testing.T) {
			err := checkUpload(tc.fileType, tc.contentType)
			if (err != nil) != tc.wantErr {
				t.Errorf("checkUpload(%s, %s) error = %v, wantErr %v", tc.fileType, tc.contentType, err, tc.wantErr)
			}
		})
	}
}
