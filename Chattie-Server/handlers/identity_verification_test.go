package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"chattie-backend/services"
)

func TestWriteIdentityVerificationUploadErrorReportsUnavailableStorage(t *testing.T) {
	response := httptest.NewRecorder()

	writeIdentityVerificationUploadError(response, "user-id", services.ErrPrivateIdentityStorageNotConfigured)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", response.Header().Get("Cache-Control"))
	}
}

func TestWriteIdentityVerificationUploadErrorKeepsInvalidImagesAsBadRequest(t *testing.T) {
	response := httptest.NewRecorder()

	writeIdentityVerificationUploadError(response, "user-id", fmt.Errorf("%w: invalid image", services.ErrInvalidIdentityImage))

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestWriteIdentityVerificationUploadErrorDistinguishesStorageFailure(t *testing.T) {
	response := httptest.NewRecorder()

	writeIdentityVerificationUploadError(response, "user-id", fmt.Errorf("%w: stage=put_object: access denied", services.ErrPrivateIdentityStorageFailure))

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}
