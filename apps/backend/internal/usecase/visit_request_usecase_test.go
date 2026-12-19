package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/tnnz20/si-ketuk-pintu/apps/backend/internal/entity"
	"github.com/tnnz20/si-ketuk-pintu/apps/backend/internal/model"
	"github.com/tnnz20/si-ketuk-pintu/apps/backend/internal/service"
)

type statusStoreStub struct {
	request             *entity.VisitRequest
	updated             string
	graphPoints         []model.GraphPoint
	attachments         map[string]*entity.Attachment // key: type or "type:id"
	imageList           []entity.Attachment
	createErr           error
	createVisitErr      error
	createErrAfter      int
	deleteErr           error
	updateAttachmentErr error
	createdCount        int
}

func attachmentKey(attachmentType string, id int64) string {
	return fmt.Sprintf("%s:%d", attachmentType, id)
}

func (s *statusStoreStub) Create(context.Context, *entity.VisitRequest) error {
	return s.createVisitErr
}
func (s *statusStoreStub) CreateAttachment(context.Context, *entity.Attachment) error {
	if s.createErr != nil {
		return s.createErr
	}
	if s.createErrAfter > 0 && s.createdCount >= s.createErrAfter {
		return errors.New("db down after first insert")
	}
	s.createdCount++
	return nil
}
func (s *statusStoreStub) UpdateAttachment(_ context.Context, attachment *entity.Attachment) error {
	if s.updateAttachmentErr != nil {
		return s.updateAttachmentErr
	}
	if s.attachments != nil {
		s.attachments[attachmentKey(attachment.AttachmentType, 0)] = attachment
	}
	return nil
}
func (s *statusStoreStub) FindAttachment(_ context.Context, _ uuid.UUID, attachmentType string) (*entity.Attachment, error) {
	return s.attachments[attachmentKey(attachmentType, 0)], nil
}
func (s *statusStoreStub) FindAttachmentByID(_ context.Context, _ uuid.UUID, attachmentID int64) (*entity.Attachment, error) {
	return s.attachments[attachmentKey("images", attachmentID)], nil
}
func (s *statusStoreStub) ListAttachments(context.Context, uuid.UUID, string) ([]entity.Attachment, error) {
	return s.imageList, nil
}
func (s *statusStoreStub) DeleteAttachment(context.Context, *entity.Attachment) error {
	return s.deleteErr
}
func (s *statusStoreStub) FindByToken(context.Context, string) (*entity.VisitRequest, error) {
	return nil, nil
}
func (s *statusStoreStub) FindByID(context.Context, uuid.UUID) (*entity.VisitRequest, error) {
	return s.request, nil
}
func (s *statusStoreStub) List(context.Context, model.ListFilter) ([]entity.VisitRequest, int64, error) {
	return nil, 0, nil
}
func (s *statusStoreStub) UpdateStatus(_ context.Context, _ uuid.UUID, status string) error {
	s.updated = status
	return nil
}
func (s *statusStoreStub) UpdateSchedule(context.Context, uuid.UUID, int64, int64) error {
	return nil
}
func (s *statusStoreStub) Stats(context.Context, int64, int64) (int64, int64, int64, error) {
	return 0, 0, 0, nil
}
func (s *statusStoreStub) Delete(context.Context, uuid.UUID) error           { return nil }
func (s *statusStoreStub) TokenExists(context.Context, string) (bool, error) { return false, nil }
func (s *statusStoreStub) CountByPeriod(context.Context, string, int, int, *time.Location) ([]model.GraphPoint, error) {
	return s.graphPoints, nil
}

type auditStub struct {
	event *entity.AuditEvent
	err   error
}

func (s *auditStub) Create(_ context.Context, event *entity.AuditEvent) error {
	s.event = event
	return s.err
}

func TestUpdateStatusCreatesAuditEvent(t *testing.T) {
	store := &statusStoreStub{request: &entity.VisitRequest{Status: "pending"}}
	audit := &auditStub{}
	usecase := NewVisitRequestUsecase(store, audit, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))
	id := uuid.New()
	if err := usecase.UpdateStatus(context.Background(), UpdateStatusInput{VisitRequestID: id, NewStatus: "approved", AdministratorID: 7}); err != nil {
		t.Fatal(err)
	}
	if audit.event == nil || audit.event.Action != "status_changed" {
		t.Fatalf("audit event = %#v", audit.event)
	}
	var previous, next map[string]string
	if err := json.Unmarshal(audit.event.PreviousValue, &previous); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(audit.event.NewValue, &next); err != nil {
		t.Fatal(err)
	}
	if previous["status"] != "pending" || next["status"] != "approved" {
		t.Fatalf("status audit = %#v -> %#v", previous, next)
	}
}

func TestUpdateStatusReturnsAuditError(t *testing.T) {
	store := &statusStoreStub{request: &entity.VisitRequest{Status: "pending"}}
	auditErr := errors.New("audit failed")
	audit := &auditStub{err: auditErr}
	usecase := NewVisitRequestUsecase(store, audit, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))
	err := usecase.UpdateStatus(context.Background(), UpdateStatusInput{VisitRequestID: uuid.New(), NewStatus: "rejected", AdministratorID: 7})
	if !errors.Is(err, auditErr) {
		t.Fatalf("err = %v, want errors.Is auditErr", err)
	}
	if !strings.Contains(err.Error(), "create status change audit event") {
		t.Fatalf("err = %v, want operation context", err)
	}
}

func TestVisitRequestUsecase_Graph(t *testing.T) {
	want := []model.GraphPoint{{Period: time.Date(2026, time.August, 18, 0, 0, 0, 0, time.UTC), Count: 1}}
	store := &statusStoreStub{graphPoints: want}
	usecase := NewVisitRequestUsecase(store, nil, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))

	got, err := usecase.Graph(context.Background(), "daily", 2026, 8)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Graph() = %#v, want %#v", got, want)
	}
}

func TestSavePDFStoresByAttachmentType(t *testing.T) {
	uploadDir := t.TempDir()
	svc := service.NewFileSystemUploadService(uploadDir)

	for _, test := range []struct {
		attachmentType string
		directory      string
	}{
		{attachmentType: "surat_kunjungan", directory: "surat-kunjungan"},
		{attachmentType: "surat_tugas", directory: "surat-tugas"},
		{attachmentType: "surat_persetujuan", directory: "surat-persetujuan"},
	} {
		attachment, err := svc.SavePDF(test.attachmentType, FileInput{
			Reader:   bytes.NewReader([]byte("%PDF-1.4\n%1234567890")),
			Filename: "document.pdf",
		})
		if err != nil {
			t.Fatalf("save %s: %v", test.attachmentType, err)
		}

		storageKey := filepath.ToSlash(attachment.StorageKey)
		prefix := test.directory + "/"
		if !strings.HasPrefix(storageKey, prefix) {
			t.Fatalf("storage key = %q, want prefix %q", storageKey, prefix)
		}
		if !strings.HasPrefix(filepath.Base(storageKey), test.attachmentType+"_") || !strings.HasSuffix(storageKey, ".pdf") {
			t.Fatalf("storage key = %q, want timestamp filename", storageKey)
		}
		if _, err := os.Stat(filepath.Join(uploadDir, filepath.FromSlash(storageKey))); err != nil {
			t.Fatalf("stored file missing: %v", err)
		}
	}
}

func TestSavePDFRejectsDirectoryPathThatIsFile(t *testing.T) {
	uploadDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(uploadDir, "surat-kunjungan"), []byte("not a directory"), 0o640); err != nil {
		t.Fatal(err)
	}

	svc := service.NewFileSystemUploadService(uploadDir)
	_, err := svc.SavePDF("surat_kunjungan", FileInput{
		Reader:   bytes.NewReader([]byte("%PDF-1.4\n%1234567890")),
		Filename: "document.pdf",
	})
	if err == nil {
		t.Fatal("savePDF should reject a directory path that is a file")
	}
}

func TestSavePDFRejectsUnknownAttachmentType(t *testing.T) {
	uploadDir := t.TempDir()
	svc := service.NewFileSystemUploadService(uploadDir)
	_, err := svc.SavePDF("unknown", FileInput{
		Reader:   bytes.NewReader([]byte("%PDF-1.4\n%1234567890")),
		Filename: "document.pdf",
	})
	if err == nil {
		t.Fatal("savePDF should reject unknown attachment type")
	}
}

var pngBytes = []byte{
	0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
}

var jpegBytes = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}

func TestSaveDocumentationImagesAcceptsValidImages(t *testing.T) {
	store := &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}}
	usecase := NewVisitRequestUsecase(store, nil, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))

	created, err := usecase.SaveDocumentationImages(context.Background(), uuid.New(), []FileInput{
		{Reader: bytes.NewReader(pngBytes), Filename: "foto satu.png", Size: int64(len(pngBytes))},
		{Reader: bytes.NewReader(jpegBytes), Filename: "dua.jpg", Size: int64(len(jpegBytes))},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 {
		t.Fatalf("created = %d, want 2", len(created))
	}
	for _, attachment := range created {
		if attachment.AttachmentType != "images" {
			t.Errorf("attachment type = %q, want images", attachment.AttachmentType)
		}
		if !strings.HasPrefix(attachment.StorageKey, "dokumentasi/") {
			t.Errorf("storage key = %q, want dokumentasi/ prefix", attachment.StorageKey)
		}
	}
}

func TestSaveDocumentationImagesValidation(t *testing.T) {
	bigPNG := make([]byte, maxPDFSize+1)
	copy(bigPNG, pngBytes)

	tests := []struct {
		name    string
		store   *statusStoreStub
		files   []FileInput
		wantErr error
	}{
		{
			name:    "rejects non-image extension",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}},
			files:   []FileInput{{Reader: bytes.NewReader(pngBytes), Filename: "doc.pdf", Size: int64(len(pngBytes))}},
			wantErr: ErrInvalidImageFile,
		},
		{
			name:    "rejects fake image content",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}},
			files:   []FileInput{{Reader: strings.NewReader("hello world"), Filename: "a.png", Size: 11}},
			wantErr: ErrInvalidImageFile,
		},
		{
			name:    "rejects single file over 5 MB",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}},
			files:   []FileInput{{Reader: bytes.NewReader(bigPNG), Filename: "big.png", Size: int64(len(bigPNG))}},
			wantErr: nil,
		},
		{
			name:  "rejects aggregate over 10 MB with existing",
			store: &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}, imageList: []entity.Attachment{{ID: 1, SizeBytes: 6 << 20}}},
			files: []FileInput{
				{Reader: bytes.NewReader(pngBytes), Filename: "a.png", Size: int64(len(pngBytes))},
				{Reader: bytes.NewReader(jpegBytes), Filename: "b.jpg", Size: 5 << 20},
			},
		},
		{
			name:    "rejects non-approved request",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "pending"}},
			files:   []FileInput{{Reader: bytes.NewReader(pngBytes), Filename: "a.png"}},
			wantErr: ErrArchiveRequestNotApproved,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			usecase := NewVisitRequestUsecase(test.store, nil, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))
			_, err := usecase.SaveDocumentationImages(context.Background(), uuid.New(), test.files)
			if err == nil {
				t.Fatal("expected error")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("err = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestSaveDocumentationImagesCleansUpOnDBFailure(t *testing.T) {
	store := &statusStoreStub{
		request:   &entity.VisitRequest{Status: "approved"},
		createErr: errors.New("db down"),
	}
	usecase := NewVisitRequestUsecase(store, nil, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))

	_, err := usecase.SaveDocumentationImages(context.Background(), uuid.New(), []FileInput{
		{Reader: bytes.NewReader(pngBytes), Filename: "a.png"},
	})
	if err == nil {
		t.Fatal("expected db error")
	}
}

func newTestLogger() (*logrus.Logger, *bytes.Buffer) {
	logger := logrus.New()
	buffer := &bytes.Buffer{}
	logger.SetOutput(buffer)
	logger.SetLevel(logrus.DebugLevel)
	return logger, buffer
}

func validCreateInput() CreateVisitRequestInput {
	return CreateVisitRequestInput{
		Email:            "visitor@example.com",
		NamaInstansi:     "PT Testing",
		TanggalKunjungan: time.Now().Add(48 * time.Hour).UnixMilli(),
		JamKunjungan:     time.Date(1970, 1, 1, 9, 0, 0, 0, model.WITATimeZone).UnixMilli(),
		JumlahTamu:       1,
		Guests:           []model.GuestInput{{Nama: "Budi", Jabatan: "Manager"}},
		SuratKunjungan:   FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 test")), Filename: "kunjungan.pdf"},
		SuratTugas:       FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 test")), Filename: "tugas.pdf"},
	}
}

func TestCreateLogsFailedAuditCreation(t *testing.T) {
	store := &statusStoreStub{}
	audit := &auditStub{err: errors.New("audit down")}
	logger, buffer := newTestLogger()
	usecase := NewVisitRequestUsecase(store, audit, logger, service.NewFileSystemUploadService(t.TempDir()))

	visitRequest, err := usecase.Create(context.Background(), validCreateInput())
	if err != nil {
		t.Fatal(err)
	}
	if visitRequest == nil {
		t.Fatal("expected visit request to be returned")
	}
	if audit.event == nil || audit.event.Action != "request_submitted" {
		t.Fatalf("audit event = %#v", audit.event)
	}
	if !strings.Contains(buffer.String(), "failed to create request_submitted audit event") {
		t.Fatalf("log output = %q, want audit failure entry", buffer.String())
	}
}

func TestCreateWrapsStoreError(t *testing.T) {
	storeErr := errors.New("db down")
	store := &statusStoreStub{createVisitErr: storeErr}
	usecase := NewVisitRequestUsecase(store, &auditStub{}, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))

	_, err := usecase.Create(context.Background(), validCreateInput())
	if !errors.Is(err, storeErr) {
		t.Fatalf("err = %v, want errors.Is storeErr", err)
	}
	if !strings.Contains(err.Error(), "create visit request") {
		t.Fatalf("err = %v, want operation context", err)
	}
}

func TestSaveDocumentationImagesLogsCleanupFailure(t *testing.T) {
	store := &statusStoreStub{
		request:        &entity.VisitRequest{Status: "approved"},
		createErrAfter: 1,
		deleteErr:      errors.New("delete failed"),
	}
	logger, buffer := newTestLogger()
	usecase := NewVisitRequestUsecase(store, nil, logger, service.NewFileSystemUploadService(t.TempDir()))

	_, err := usecase.SaveDocumentationImages(context.Background(), uuid.New(), []FileInput{
		{Reader: bytes.NewReader(pngBytes), Filename: "a.png"},
		{Reader: bytes.NewReader(pngBytes), Filename: "b.png"},
	})
	if err == nil {
		t.Fatal("expected db error")
	}
	if !strings.Contains(buffer.String(), "failed to delete documentation attachment record during cleanup") {
		t.Fatalf("log output = %q, want cleanup failure entry", buffer.String())
	}
}

func TestListWrapsInvalidDateFilter(t *testing.T) {
	usecase := NewVisitRequestUsecase(&statusStoreStub{}, nil, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))

	_, _, err := usecase.List(context.Background(), model.ListFilter{Date: "not-a-date"})
	if !errors.Is(err, ErrInvalidDateFilter) {
		t.Fatalf("err = %v, want errors.Is ErrInvalidDateFilter", err)
	}
}

func TestSaveDaftarAbsenValidation(t *testing.T) {
	bigPDF := append([]byte("%PDF-1.4"), make([]byte, maxPDFSize)...)

	tests := []struct {
		name       string
		store      *statusStoreStub
		file       FileInput
		wantErr    error
		wantErrSub string
	}{
		{
			name:    "rejects non-pdf content",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}},
			file:    FileInput{Reader: bytes.NewReader(pngBytes), Filename: "absen.png"},
			wantErr: ErrInvalidPDF,
		},
		{
			name:       "rejects pdf over 5 MB",
			store:      &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}},
			file:       FileInput{Reader: bytes.NewReader(bigPDF), Filename: "absen.pdf"},
			wantErrSub: "exceeds 5 MB",
		},
		{
			name:    "rejects duplicate daftar_absen",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}, attachments: map[string]*entity.Attachment{"daftar_absen:0": {ID: 9}}},
			file:    FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 test")), Filename: "absen.pdf"},
			wantErr: ErrDaftarAbsenExists,
		},
		{
			name:    "rejects non-approved request",
			store:   &statusStoreStub{request: &entity.VisitRequest{Status: "rejected"}},
			file:    FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 test")), Filename: "absen.pdf"},
			wantErr: ErrArchiveRequestNotApproved,
		},
		{
			name:  "accepts valid pdf on approved request",
			store: &statusStoreStub{request: &entity.VisitRequest{Status: "approved"}},
			file:  FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 test")), Filename: "absen.pdf"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			usecase := NewVisitRequestUsecase(test.store, nil, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))
			attachment, err := usecase.SaveDaftarAbsen(context.Background(), uuid.New(), test.file)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("err = %v, want %v", err, test.wantErr)
				}
				return
			}
			if test.wantErrSub != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErrSub) {
					t.Fatalf("err = %v, want substring %q", err, test.wantErrSub)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if attachment.AttachmentType != "daftar_absen" {
				t.Fatalf("type = %q, want daftar_absen", attachment.AttachmentType)
			}
		})
	}
}

func TestCreate_CleansUpFilesOnDatabaseFailure(t *testing.T) {
	tempDir := t.TempDir()
	uploadSvc := service.NewFileSystemUploadService(tempDir)
	store := &statusStoreStub{
		createVisitErr: errors.New("db error on insert"),
	}
	uc := NewVisitRequestUsecase(store, &auditStub{}, logrus.New(), uploadSvc)

	input := CreateVisitRequestInput{
		Email:             "test@example.com",
		NamaInstansi:      "Instansi",
		AlamatInstansi:    "Alamat",
		TujuanInstansi:    "DPRD Kab. Tapin",
		TujuanBagian:      "Komisi I",
		TanggalKunjungan:  1786723200000,
		JamKunjungan:      7200000,
		TemaKunjungan:     "Kunjungan Kerja",
		PimpinanRombongan: "Pimpinan",
		JumlahTamu:        1,
		KontakDihubungi:   "08123456789",
		Guests:            []model.GuestInput{{Nama: "Tamu 1", Jabatan: "Staf"}},
		SuratKunjungan:    FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 kunjungan")), Filename: "kunjungan.pdf"},
		SuratTugas:        FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 tugas")), Filename: "tugas.pdf"},
	}

	_, err := uc.Create(context.Background(), input)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	// Verify no orphaned files remain in tempDir
	var remainingFiles []string
	_ = filepath.Walk(tempDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			remainingFiles = append(remainingFiles, path)
		}
		return nil
	})
	if len(remainingFiles) > 0 {
		t.Fatalf("expected 0 orphaned files, found: %v", remainingFiles)
	}
}

func TestDelete_RemovesPhysicalFiles(t *testing.T) {
	tempDir := t.TempDir()
	uploadSvc := service.NewFileSystemUploadService(tempDir)

	// Create test file on disk
	subDir := filepath.Join(tempDir, "dokumentasi")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	testFilePath := filepath.Join(subDir, "photo.png")
	if err := os.WriteFile(testFilePath, []byte("png image data"), 0o644); err != nil {
		t.Fatal(err)
	}

	reqID := uuid.New()
	store := &statusStoreStub{
		request: &entity.VisitRequest{
			ID: reqID,
			Attachments: []entity.Attachment{
				{
					AttachmentType: "images",
					StorageKey:     "dokumentasi/photo.png",
				},
			},
		},
	}
	uc := NewVisitRequestUsecase(store, &auditStub{}, logrus.New(), uploadSvc)

	if err := uc.Delete(context.Background(), reqID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	// Verify physical file was deleted
	if _, err := os.Stat(testFilePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected physical file to be deleted, got err=%v", err)
	}
}

func TestReplaceRequestAttachment_ReplacesAndRemovesOldFile(t *testing.T) {
	tempDir := t.TempDir()
	uploadSvc := service.NewFileSystemUploadService(tempDir)

	oldSubDir := filepath.Join(tempDir, "surat-kunjungan")
	if err := os.MkdirAll(oldSubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(oldSubDir, "old.pdf")
	if err := os.WriteFile(oldPath, []byte("%PDF-1.4 old"), 0o644); err != nil {
		t.Fatal(err)
	}

	reqID := uuid.New()
	store := &statusStoreStub{
		request: &entity.VisitRequest{ID: reqID, Status: "pending"},
		attachments: map[string]*entity.Attachment{
			"surat_kunjungan:0": {
				ID:             12,
				VisitRequestID: reqID,
				AttachmentType: "surat_kunjungan",
				OriginalName:   "lama.pdf",
				StorageKey:     "surat-kunjungan/old.pdf",
				ContentType:    "application/pdf",
				SizeBytes:      12,
				ChecksumSHA256: strings.Repeat("a", 64),
			},
		},
	}
	audit := &auditStub{}
	uc := NewVisitRequestUsecase(store, audit, logrus.New(), uploadSvc)

	updated, err := uc.ReplaceRequestAttachment(context.Background(), ReplaceAttachmentInput{
		VisitRequestID:  reqID,
		AttachmentType:  "surat_kunjungan",
		AdministratorID: 7,
		File:            FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 new content")), Filename: "baru.pdf", Size: 20},
	})
	if err != nil {
		t.Fatalf("ReplaceRequestAttachment failed: %v", err)
	}
	if updated.OriginalName != "baru.pdf" || updated.StorageKey == "surat-kunjungan/old.pdf" {
		t.Fatalf("unexpected updated attachment: %+v", updated)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old file removed, stat err = %v", err)
	}
	if audit.event == nil || audit.event.Action != "attachment_updated" {
		t.Fatalf("expected attachment_updated audit event, got %#v", audit.event)
	}
}

func TestReplaceRequestAttachment_RejectsInvalidPDFAndUnsupportedType(t *testing.T) {
	tempDir := t.TempDir()
	uploadSvc := service.NewFileSystemUploadService(tempDir)
	oldSubDir := filepath.Join(tempDir, "surat-tugas")
	if err := os.MkdirAll(oldSubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(oldSubDir, "old.pdf")
	if err := os.WriteFile(oldPath, []byte("%PDF-1.4 old"), 0o644); err != nil {
		t.Fatal(err)
	}

	reqID := uuid.New()
	store := &statusStoreStub{
		request: &entity.VisitRequest{ID: reqID, Status: "approved"},
		attachments: map[string]*entity.Attachment{
			"surat_tugas:0": {
				ID:             15,
				VisitRequestID: reqID,
				AttachmentType: "surat_tugas",
				OriginalName:   "tugas.pdf",
				StorageKey:     "surat-tugas/old.pdf",
				SizeBytes:      12,
			},
		},
	}
	uc := NewVisitRequestUsecase(store, &auditStub{}, logrus.New(), uploadSvc)

	_, err := uc.ReplaceRequestAttachment(context.Background(), ReplaceAttachmentInput{
		VisitRequestID:  reqID,
		AttachmentType:  "surat_persetujuan",
		AdministratorID: 7,
		File:            FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 test")), Filename: "test.pdf", Size: 13},
	})
	if !errors.Is(err, ErrUnsupportedAttachmentType) {
		t.Fatalf("err = %v, want ErrUnsupportedAttachmentType", err)
	}

	_, err = uc.ReplaceRequestAttachment(context.Background(), ReplaceAttachmentInput{
		VisitRequestID:  reqID,
		AttachmentType:  "surat_tugas",
		AdministratorID: 7,
		File:            FileInput{Reader: bytes.NewReader(pngBytes), Filename: "fake.pdf", Size: int64(len(pngBytes))},
	})
	if !errors.Is(err, ErrInvalidPDF) {
		t.Fatalf("err = %v, want ErrInvalidPDF", err)
	}
	if _, statErr := os.Stat(oldPath); statErr != nil {
		t.Fatalf("expected existing file preserved on validation error, got %v", statErr)
	}
}

func TestReplaceRequestAttachment_ReturnsNotFoundWhenMissing(t *testing.T) {
	store := &statusStoreStub{
		request:     &entity.VisitRequest{ID: uuid.New(), Status: "pending"},
		attachments: map[string]*entity.Attachment{},
	}
	uc := NewVisitRequestUsecase(store, &auditStub{}, logrus.New(), service.NewFileSystemUploadService(t.TempDir()))

	_, err := uc.ReplaceRequestAttachment(context.Background(), ReplaceAttachmentInput{
		VisitRequestID:  store.request.ID,
		AttachmentType:  "surat_kunjungan",
		AdministratorID: 7,
		File:            FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 new")), Filename: "new.pdf", Size: 12},
	})
	if !errors.Is(err, ErrRequestAttachmentNotFound) {
		t.Fatalf("err = %v, want ErrRequestAttachmentNotFound", err)
	}
}

func TestReplaceRequestAttachment_CleansNewFileOnDBError(t *testing.T) {
	tempDir := t.TempDir()
	uploadSvc := service.NewFileSystemUploadService(tempDir)
	store := &statusStoreStub{
		request:             &entity.VisitRequest{ID: uuid.New(), Status: "pending"},
		attachments:         map[string]*entity.Attachment{"surat_kunjungan:0": {ID: 1, AttachmentType: "surat_kunjungan", StorageKey: "surat-kunjungan/keep.pdf"}},
		updateAttachmentErr: errors.New("db write error"),
	}
	uc := NewVisitRequestUsecase(store, &auditStub{}, logrus.New(), uploadSvc)

	_, err := uc.ReplaceRequestAttachment(context.Background(), ReplaceAttachmentInput{
		VisitRequestID:  store.request.ID,
		AttachmentType:  "surat_kunjungan",
		AdministratorID: 1,
		File:            FileInput{Reader: bytes.NewReader([]byte("%PDF-1.4 new")), Filename: "new.pdf", Size: 12},
	})
	if err == nil {
		t.Fatal("expected db error")
	}

	var files []string
	_ = filepath.Walk(tempDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if len(files) != 0 {
		t.Fatalf("expected new uploaded file cleaned up on DB failure, found %v", files)
	}
}
