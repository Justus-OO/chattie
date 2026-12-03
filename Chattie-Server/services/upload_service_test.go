package services

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestSaveFileUploadsToS3CompatibleBucket(t *testing.T) {
	type uploadedObject struct {
		method      string
		path        string
		contentType string
		body        []byte
	}
	received := make(chan uploadedObject, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read uploaded object: %v", err)
		}
		received <- uploadedObject{
			method:      r.Method,
			path:        r.URL.Path,
			contentType: r.Header.Get("Content-Type"),
			body:        body,
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := s3.NewFromConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("test-key", "test-secret", ""),
	}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(server.URL)
		options.UsePathStyle = true
	})
	storage := &UploadService{
		Client:    client,
		Bucket:    "private-bucket",
		PublicURL: "https://download.example.test/private-bucket",
	}
	image := []byte("GIF89a\x01\x00\x01\x00")
	file, err := os.CreateTemp(t.TempDir(), "avatar-*.gif")
	if err != nil {
		t.Fatalf("failed to create test upload: %v", err)
	}
	defer file.Close()
	if _, err := file.Write(image); err != nil {
		t.Fatalf("failed to write test upload: %v", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("failed to rewind test upload: %v", err)
	}

	fileHeader := &multipart.FileHeader{Filename: "avatar.gif", Size: int64(len(image))}
	storageURL, size, err := storage.SaveFile(file, fileHeader, "profiles")
	if err != nil {
		t.Fatalf("SaveFile returned an error: %v", err)
	}
	if size != int64(len(image)) {
		t.Fatalf("expected uploaded size %d, got %d", len(image), size)
	}
	if !strings.HasPrefix(storageURL, storage.PublicURL+"/profiles/") {
		t.Fatalf("unexpected canonical storage URL: %s", storageURL)
	}

	select {
	case uploaded := <-received:
		if uploaded.method != http.MethodPut {
			t.Fatalf("expected PUT, got %s", uploaded.method)
		}
		if !strings.HasPrefix(uploaded.path, "/private-bucket/profiles/") {
			t.Fatalf("unexpected S3 object path: %s", uploaded.path)
		}
		if uploaded.contentType != "image/gif" {
			t.Fatalf("expected detected image/gif content type, got %s", uploaded.contentType)
		}
		if !bytes.Equal(uploaded.body, image) {
			t.Fatal("uploaded object body did not match the source file")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("S3-compatible endpoint did not receive the uploaded object")
	}
}

func TestReadURLReturnsCanonicalURLForPublicBucket(t *testing.T) {
	storage := &UploadService{PublicBucket: true}
	rawURL := "https://cdn.example.test/bucket/photo.jpg"

	got, err := storage.ReadURL(context.Background(), rawURL, time.Minute)
	if err != nil {
		t.Fatalf("ReadURL returned an error: %v", err)
	}
	if got != rawURL {
		t.Fatalf("expected public URL %q, got %q", rawURL, got)
	}
}

func TestReadURLDoesNotExposePrivateURLWithoutPresigning(t *testing.T) {
	storage := &UploadService{
		Bucket:    "private-bucket",
		PublicURL: "https://download.example.test/private-bucket",
	}
	rawURL := storage.PublicURL + "/photo.jpg"

	got, err := storage.ReadURL(context.Background(), rawURL, time.Minute)
	if err == nil {
		t.Fatal("expected private media URL signing to fail without a configured client")
	}
	if got == rawURL {
		t.Fatal("private bucket returned the canonical URL without signing")
	}
}

func TestReadURLPresignsPrivateBucketFile(t *testing.T) {
	client := s3.NewFromConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("test-key", "test-secret", ""),
	}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String("https://s3.example.test")
		options.UsePathStyle = true
	})
	storage := &UploadService{
		Client:    client,
		Bucket:    "private-bucket",
		PublicURL: "https://download.example.test/private-bucket",
	}

	got, err := storage.ReadURL(context.Background(), storage.PublicURL+"/chat/photo.jpg", 5*time.Minute)
	if err != nil {
		t.Fatalf("ReadURL returned an error: %v", err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("ReadURL returned an invalid URL: %v", err)
	}
	if parsed.Host != "s3.example.test" || parsed.Path != "/private-bucket/chat/photo.jpg" {
		t.Fatalf("unexpected presigned object URL: %s", got)
	}
	if !strings.Contains(parsed.RawQuery, "X-Amz-Signature=") || parsed.Query().Get("X-Amz-Expires") != "300" {
		t.Fatalf("expected a signed URL with a 5-minute expiry, got %s", got)
	}
}

func TestCanonicalFileURLRemovesPresignedQuery(t *testing.T) {
	storage := &UploadService{
		PublicURL: "https://download.example.test/private-bucket",
	}

	got, err := storage.CanonicalFileURL(
		"https://download.example.test/private-bucket/chat/photo.jpg?X-Amz-Signature=temporary",
	)
	if err != nil {
		t.Fatalf("CanonicalFileURL returned an error: %v", err)
	}
	want := "https://download.example.test/private-bucket/chat/photo.jpg"
	if got != want {
		t.Fatalf("expected canonical URL %q, got %q", want, got)
	}
}

func TestCanonicalFileURLRejectsOtherStorageHosts(t *testing.T) {
	storage := &UploadService{
		PublicURL: "https://download.example.test/private-bucket",
	}

	if _, err := storage.CanonicalFileURL("https://other.example.test/private-bucket/photo.jpg"); err == nil {
		t.Fatal("expected a URL from a different host to be rejected")
	}
}

func TestSavePrivateIdentityImageUsesExistingBucketWithKYCFolder(t *testing.T) {
	type uploadedObject struct {
		method string
		path   string
	}
	received := make(chan uploadedObject, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		received <- uploadedObject{method: r.Method, path: r.URL.Path}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := s3.NewFromConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("test-key", "test-secret", ""),
	}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(server.URL)
		options.UsePathStyle = true
	})
	storage := &UploadService{
		Client:                 client,
		Bucket:                 "shared-private",
		PrivateBucket:          "shared-private",
		PrivateBucketConfirmed: true,
	}
	var imageBytes bytes.Buffer
	sourceImage := image.NewRGBA(image.Rect(0, 0, 2, 2))
	sourceImage.Set(0, 0, color.White)
	if err := png.Encode(&imageBytes, sourceImage); err != nil {
		t.Fatalf("encode test image: %v", err)
	}
	file, err := os.CreateTemp(t.TempDir(), "identity-*.png")
	if err != nil {
		t.Fatalf("create test image file: %v", err)
	}
	defer file.Close()
	if _, err := file.Write(imageBytes.Bytes()); err != nil {
		t.Fatalf("write test image: %v", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("rewind test image: %v", err)
	}

	key, err := storage.SavePrivateIdentityImage(
		context.Background(),
		file,
		&multipart.FileHeader{Filename: "identity.png", Size: int64(imageBytes.Len())},
		"identity-verification/user-id",
	)
	if err != nil {
		t.Fatalf("SavePrivateIdentityImage returned an error: %v", err)
	}
	if !strings.HasPrefix(key, "identity-verification/user-id/") {
		t.Fatalf("unexpected private object key: %s", key)
	}
	select {
	case uploaded := <-received:
		if uploaded.method != http.MethodPut || !strings.HasPrefix(uploaded.path, "/shared-private/identity-verification/user-id/") {
			t.Fatalf("identity image was not uploaded under the KYC folder in the existing bucket: %+v", uploaded)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("private S3-compatible endpoint did not receive the identity image")
	}
}

func TestReadPrivateIdentityImageLoadsValidatedImageFromPrivateBucket(t *testing.T) {
	var imageBytes bytes.Buffer
	sourceImage := image.NewRGBA(image.Rect(0, 0, 2, 2))
	sourceImage.Set(0, 0, color.White)
	if err := png.Encode(&imageBytes, sourceImage); err != nil {
		t.Fatalf("encode test image: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/kyc-private/identity-verification/user-id/pose.png" {
			t.Errorf("unexpected private image request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(imageBytes.Bytes())
	}))
	defer server.Close()

	client := s3.NewFromConfig(aws.Config{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("test-key", "test-secret", ""),
	}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(server.URL)
		options.UsePathStyle = true
	})
	storage := &UploadService{
		Client:                 client,
		PrivateBucket:          "kyc-private",
		PrivateBucketConfirmed: true,
	}
	got, mimeType, err := storage.ReadPrivateIdentityImage(
		context.Background(),
		"identity-verification/user-id/pose.png",
	)
	if err != nil {
		t.Fatalf("ReadPrivateIdentityImage returned an error: %v", err)
	}
	if mimeType != "image/png" || !bytes.Equal(got, imageBytes.Bytes()) {
		t.Fatalf("unexpected private image result: mime=%q, size=%d", mimeType, len(got))
	}
}

func TestSavePrivateIdentityImageFailsClosedWithoutPrivateBucketConfirmation(t *testing.T) {
	storage := &UploadService{PrivateBucket: "kyc-private"}
	if _, err := storage.SavePrivateIdentityImage(
		context.Background(),
		nil,
		nil,
		"identity-verification/user-id",
	); !errors.Is(err, ErrPrivateIdentityStorageNotConfigured) {
		t.Fatal("expected identity image upload to fail without confirmed private bucket configuration")
	}
	if storage.PrivateIdentityStorageConfigured() {
		t.Fatal("storage without a client and explicit private-bucket confirmation must be unavailable")
	}
}

func TestNewUploadServiceReusesOnlyConfirmedPrivateB2BucketForKYC(t *testing.T) {
	t.Setenv("B2_ENDPOINT", "https://s3.example.test")
	t.Setenv("B2_REGION", "us-east-1")
	t.Setenv("B2_BUCKET_NAME", "shared-bucket")
	t.Setenv("B2_KEY_ID", "test-key")
	t.Setenv("B2_APPLICATION_KEY", "test-secret")
	t.Setenv("B2_PUBLIC_URL", "https://download.example.test/shared-bucket")

	t.Setenv("B2_BUCKET_PUBLIC", "false")
	privateStorage := NewUploadService()
	if privateStorage.PrivateBucket != "shared-bucket" || !privateStorage.PrivateIdentityStorageConfigured() {
		t.Fatal("expected KYC to reuse the existing bucket when it is explicitly private")
	}

	t.Setenv("B2_BUCKET_PUBLIC", "true")
	publicStorage := NewUploadService()
	if publicStorage.PrivateIdentityStorageConfigured() {
		t.Fatal("KYC storage must fail closed when the shared bucket is public")
	}
}
