package usecase

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"github.com/tnnz20/si-ketuk-pintu/apps/backend/internal/entity"
	"github.com/tnnz20/si-ketuk-pintu/apps/backend/internal/model"
	"github.com/tnnz20/si-ketuk-pintu/apps/backend/internal/service"
)

const (
	tokenAlphabet   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	tokenSuffixLen  = 5
	maxTokenRetries = 10
	maxPDFSize      = service.MaxPDFSize
)

const (
	// maxImagesTotalSize caps the aggregate size of all `images` attachments per request.
	maxImagesTotalSize = service.MaxDocumentationTotalSize
	documentationDir   = "dokumentasi"
	daftarAbsenDir     = "daftar-absen"
)

var (
	ErrInvalidPDF                 = service.ErrInvalidPDF
	ErrInvalidImageFile           = service.ErrInvalidImageFile
	ErrInvalidDateFilter          = errors.New("invalid date filter")
	ErrApprovalLetterNotAllowed   = errors.New("approval letter requires approved request")
	ErrApprovalLetterExists       = errors.New("approval letter already exists")
	ErrApprovalLetterNotFound     = errors.New("approval letter not found")
	ErrRescheduleLetterNotAllowed = errors.New("reschedule letter requires pending request")
	ErrRescheduleLetterNotFound   = errors.New("reschedule letter not found")
	ErrArchiveRequestNotApproved  = errors.New("archive actions require an approved request")
	ErrDocumentationNotFound      = errors.New("documentation image not found")
	ErrDaftarAbsenExists          = errors.New("attendance list already exists")
	ErrDaftarAbsenNotFound        = errors.New("attendance list not found")
	ErrUnsupportedAttachmentType  = errors.New("attachment type must be surat_kunjungan or surat_tugas")
	ErrRequestAttachmentNotFound  = errors.New("attachment not found")
)

// VisitRequestStore defines the persistence operations required by
// VisitRequestUsecase.
type VisitRequestStore interface {
	Create(ctx context.Context, visitRequest *entity.VisitRequest) error
	CreateAttachment(ctx context.Context, attachment *entity.Attachment) error
	UpdateAttachment(ctx context.Context, attachment *entity.Attachment) error
	FindAttachment(ctx context.Context, visitRequestID uuid.UUID, attachmentType string) (*entity.Attachment, error)
	FindAttachmentByID(ctx context.Context, visitRequestID uuid.UUID, attachmentID int64) (*entity.Attachment, error)
	ListAttachments(ctx context.Context, visitRequestID uuid.UUID, attachmentType string) ([]entity.Attachment, error)
	DeleteAttachment(ctx context.Context, attachment *entity.Attachment) error
	FindByToken(ctx context.Context, token string) (*entity.VisitRequest, error)
	FindByID(ctx context.Context, id uuid.UUID) (*entity.VisitRequest, error)
	List(ctx context.Context, filter model.ListFilter) ([]entity.VisitRequest, int64, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status string) error
	UpdateSchedule(ctx context.Context, id uuid.UUID, tanggalKunjungan int64, jamKunjungan int64) error
	Stats(ctx context.Context, start, end int64) (int64, int64, int64, error)
	CountByPeriod(ctx context.Context, period string, year, month int, loc *time.Location) ([]model.GraphPoint, error)
	Delete(ctx context.Context, id uuid.UUID) error
	TokenExists(ctx context.Context, token string) (bool, error)
}

// AuditEventCreator persists audit trail events.
type AuditEventCreator interface {
	Create(ctx context.Context, event *entity.AuditEvent) error
}

// UpdateStatusInput identifies a visit request status change and the
// administrator performing it.
type UpdateStatusInput struct {
	VisitRequestID  uuid.UUID
	NewStatus       string
	AdministratorID int64
}

// RescheduleInput identifies a visit request schedule change and the
// administrator performing it.
type RescheduleInput struct {
	VisitRequestID  uuid.UUID
	NewDate         int64
	NewTime         int64
	AdministratorID int64
}

// VisitRequestUsecase orchestrates visit request business logic: creation,
// review, rescheduling, and archive attachment management.
type VisitRequestUsecase struct {
	store    VisitRequestStore
	auditor  AuditEventCreator
	logger   *logrus.Logger
	uploader service.UploadService
}

// NewVisitRequestUsecase creates a VisitRequestUsecase using the given
// store, auditor, logger, and upload service.
func NewVisitRequestUsecase(
	store VisitRequestStore,
	auditor AuditEventCreator,
	logger *logrus.Logger,
	uploader service.UploadService,
) *VisitRequestUsecase {
	return &VisitRequestUsecase{
		store:    store,
		auditor:  auditor,
		logger:   logger,
		uploader: uploader,
	}
}

// FileInput describes an uploaded file: its content reader, original
// filename, and declared size in bytes.
type FileInput = model.FileInput

// CreateVisitRequestInput holds all visitor-provided data for a new visit
// request, including the required PDF letters.
type CreateVisitRequestInput struct {
	Email             string
	NamaInstansi      string
	AlamatInstansi    string
	TujuanInstansi    string
	TujuanBagian      string
	TanggalKunjungan  int64
	JamKunjungan      int64
	TemaKunjungan     string
	PimpinanRombongan string
	JumlahTamu        int
	KontakDihubungi   string
	Guests            []model.GuestInput
	SuratKunjungan    FileInput
	SuratTugas        FileInput
}

// Create persists a new pending visit request with its guests and PDF
// attachments, generating a unique public token and a request_submitted
// audit event.
func (u *VisitRequestUsecase) Create(
	ctx context.Context,
	input CreateVisitRequestInput,
) (*entity.VisitRequest, error) {
	if len(input.Guests) != input.JumlahTamu {
		return nil, fmt.Errorf("guest count (%d) does not match jumlah_tamu (%d)", len(input.Guests), input.JumlahTamu)
	}

	token, err := u.generateUniqueToken(ctx)
	if err != nil {
		return nil, err
	}

	visitRequest := &entity.VisitRequest{
		Token:             token,
		Email:             input.Email,
		NamaInstansi:      input.NamaInstansi,
		AlamatInstansi:    input.AlamatInstansi,
		TujuanInstansi:    input.TujuanInstansi,
		TujuanBagian:      input.TujuanBagian,
		TanggalKunjungan:  input.TanggalKunjungan,
		JamKunjungan:      input.JamKunjungan,
		TemaKunjungan:     input.TemaKunjungan,
		PimpinanRombongan: input.PimpinanRombongan,
		JumlahTamu:        input.JumlahTamu,
		KontakDihubungi:   input.KontakDihubungi,
		Status:            "pending",
	}

	guests := make([]entity.Guest, 0, len(input.Guests))
	for i, g := range input.Guests {
		guests = append(guests, entity.Guest{
			GuestOrder: i + 1,
			Nama:       strings.TrimSpace(g.Nama),
			Jabatan:    strings.TrimSpace(g.Jabatan),
		})
	}
	visitRequest.Guests = guests

	suratKunjunganAttachment, err := u.uploader.SavePDF("surat_kunjungan", input.SuratKunjungan)
	if err != nil {
		return nil, fmt.Errorf("save surat_kunjungan: %w", err)
	}

	suratTugasAttachment, err := u.uploader.SavePDF("surat_tugas", input.SuratTugas)
	if err != nil {
		if u.uploader != nil {
			if removeErr := u.uploader.DeleteFile(suratKunjunganAttachment.StorageKey); removeErr != nil {
				u.logger.WithError(removeErr).WithField("storage_key", suratKunjunganAttachment.StorageKey).Error("failed to remove surat_kunjungan after surat_tugas failure")
			}
		}
		return nil, fmt.Errorf("save surat_tugas: %w", err)
	}

	visitRequest.Attachments = []entity.Attachment{*suratKunjunganAttachment, *suratTugasAttachment}

	if err := u.store.Create(ctx, visitRequest); err != nil {
		if u.uploader != nil {
			if removeErr := u.uploader.DeleteFile(suratKunjunganAttachment.StorageKey); removeErr != nil {
				u.logger.WithError(removeErr).WithField("storage_key", suratKunjunganAttachment.StorageKey).Error("failed to remove surat_kunjungan after db failure")
			}
			if removeErr := u.uploader.DeleteFile(suratTugasAttachment.StorageKey); removeErr != nil {
				u.logger.WithError(removeErr).WithField("storage_key", suratTugasAttachment.StorageKey).Error("failed to remove surat_tugas after db failure")
			}
		}
		return nil, fmt.Errorf("create visit request: %w", err)
	}

	auditValue, err := json.Marshal(map[string]string{"status": "pending"})
	if err != nil {
		return nil, fmt.Errorf("marshal request_submitted audit value: %w", err)
	}
	if err := u.auditor.Create(ctx, &entity.AuditEvent{
		VisitRequestID: &visitRequest.ID,
		ActorType:      "visitor",
		Action:         "request_submitted",
		PreviousValue:  json.RawMessage("{}"),
		NewValue:       auditValue,
		OccurredAt:     time.Now().UnixMilli(),
	}); err != nil {
		u.logger.WithError(err).WithField("visit_request_id", visitRequest.ID).Error("failed to create request_submitted audit event")
	}

	return visitRequest, nil
}

// FindByToken returns the visit request with the given public token.
func (u *VisitRequestUsecase) FindByToken(ctx context.Context, token string) (*entity.VisitRequest, error) {
	return u.store.FindByToken(ctx, token)
}

// FindByID returns the visit request with the given UUID.
func (u *VisitRequestUsecase) FindByID(ctx context.Context, id uuid.UUID) (*entity.VisitRequest, error) {
	return u.store.FindByID(ctx, id)
}

// List returns visit requests matching the filter, converting a YYYY-MM-DD
// date filter (in WITA) to an epoch range first.
func (u *VisitRequestUsecase) List(
	ctx context.Context,
	filter model.ListFilter,
) ([]entity.VisitRequest, int64, error) {
	if filter.Date != "" {
		parsed, err := time.ParseInLocation("2006-01-02", filter.Date, model.WITATimeZone)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: date must be in YYYY-MM-DD format", ErrInvalidDateFilter)
		}
		filter.DateEpoch = parsed.UnixMilli()
	}
	return u.store.List(ctx, filter)
}

// Stats returns the count of requests created today (WITA), the pending
// count, and the total count.
func (u *VisitRequestUsecase) Stats(ctx context.Context) (int64, int64, int64, error) {
	now := time.Now().In(model.WITATimeZone)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, model.WITATimeZone).UnixMilli()
	return u.store.Stats(ctx, start, start+24*60*60*1000)
}

// Graph returns per-day, per-month, or per-year visit request counts in
// WITA for the given year and (for daily) month.
func (u *VisitRequestUsecase) Graph(ctx context.Context, period string, year, month int) ([]model.GraphPoint, error) {
	return u.store.CountByPeriod(ctx, period, year, month, model.WITATimeZone)
}

// Delete removes a visit request, all its related records, and files on disk.
func (u *VisitRequestUsecase) Delete(ctx context.Context, id uuid.UUID) error {
	request, err := u.store.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := u.store.Delete(ctx, id); err != nil {
		return err
	}
	if request != nil && u.uploader != nil {
		for _, attachment := range request.Attachments {
			if removeErr := u.uploader.DeleteFile(attachment.StorageKey); removeErr != nil {
				u.logger.WithError(removeErr).WithField("storage_key", attachment.StorageKey).Warn("failed to remove attachment file during request deletion")
			}
		}
	}
	return nil
}

// SaveApprovalLetter stores a surat_persetujuan PDF for an approved
// request, returning ErrApprovalLetterNotAllowed if the request is not
// approved or ErrApprovalLetterExists if one already exists.
func (u *VisitRequestUsecase) SaveApprovalLetter(ctx context.Context, requestID uuid.UUID, file FileInput) (*entity.Attachment, error) {
	request, err := u.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if request.Status != "approved" {
		return nil, ErrApprovalLetterNotAllowed
	}
	existing, err := u.store.FindAttachment(ctx, requestID, "surat_persetujuan")
	if err == nil && existing != nil {
		return nil, ErrApprovalLetterExists
	}
	if err != nil {
		return nil, err
	}

	attachment, err := u.uploader.SavePDF("surat_persetujuan", file)
	if err != nil {
		return nil, err
	}
	attachment.VisitRequestID = requestID
	if err := u.store.CreateAttachment(ctx, attachment); err != nil {
		if removeErr := u.uploader.DeleteFile(attachment.StorageKey); removeErr != nil {
			u.logger.WithError(removeErr).WithField("storage_key", attachment.StorageKey).Error("failed to remove orphaned approval letter file")
		}
		return nil, err
	}
	return attachment, nil
}

// SaveRescheduleLetter stores a surat_reschedule PDF for a pending
// request, replacing any existing reschedule letter.
func (u *VisitRequestUsecase) SaveRescheduleLetter(ctx context.Context, requestID uuid.UUID, file FileInput) (*entity.Attachment, error) {
	request, err := u.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if request.Status != "pending" {
		return nil, ErrRescheduleLetterNotAllowed
	}
	if existing, err := u.store.FindAttachment(ctx, requestID, "surat_reschedule"); err == nil && existing != nil {
		if removeErr := u.uploader.DeleteFile(existing.StorageKey); removeErr != nil {
			u.logger.WithError(removeErr).WithField("storage_key", existing.StorageKey).Error("failed to remove replaced reschedule letter file")
		}
		if err := u.store.DeleteAttachment(ctx, existing); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	attachment, err := u.uploader.SavePDF("surat_reschedule", file)
	if err != nil {
		return nil, err
	}
	attachment.VisitRequestID = requestID
	if err := u.store.CreateAttachment(ctx, attachment); err != nil {
		if removeErr := u.uploader.DeleteFile(attachment.StorageKey); removeErr != nil {
			u.logger.WithError(removeErr).WithField("storage_key", attachment.StorageKey).Error("failed to remove orphaned reschedule letter file")
		}
		return nil, err
	}
	return attachment, nil
}

// DeleteRescheduleLetter removes the reschedule letter and its file,
// returning ErrRescheduleLetterNotFound if absent.
func (u *VisitRequestUsecase) DeleteRescheduleLetter(ctx context.Context, requestID uuid.UUID) error {
	attachment, err := u.store.FindAttachment(ctx, requestID, "surat_reschedule")
	if err != nil {
		return err
	}
	if attachment == nil {
		return ErrRescheduleLetterNotFound
	}
	if err := u.uploader.DeleteFile(attachment.StorageKey); err != nil {
		return fmt.Errorf("delete reschedule letter file: %w", err)
	}
	return u.store.DeleteAttachment(ctx, attachment)
}

// DeleteApprovalLetter removes the approval letter and its file, returning
// ErrApprovalLetterNotFound if absent.
func (u *VisitRequestUsecase) DeleteApprovalLetter(ctx context.Context, requestID uuid.UUID) error {
	attachment, err := u.store.FindAttachment(ctx, requestID, "surat_persetujuan")
	if err != nil {
		return err
	}
	if attachment == nil {
		return ErrApprovalLetterNotFound
	}
	if err := u.uploader.DeleteFile(attachment.StorageKey); err != nil {
		return fmt.Errorf("delete approval letter file: %w", err)
	}
	return u.store.DeleteAttachment(ctx, attachment)
}

// SaveDocumentationImages stores documentation images for an approved
// request, enforcing per-file and aggregate size limits and cleaning up on
// partial failure.
func (u *VisitRequestUsecase) SaveDocumentationImages(ctx context.Context, requestID uuid.UUID, files []FileInput) ([]entity.Attachment, error) {
	request, err := u.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if request.Status != "approved" {
		return nil, ErrArchiveRequestNotApproved
	}

	existing, err := u.store.ListAttachments(ctx, requestID, "images")
	if err != nil {
		return nil, err
	}

	var existingTotal int64
	for _, attachment := range existing {
		existingTotal += attachment.SizeBytes
	}

	var incomingTotal int64
	for _, file := range files {
		if file.Size > maxPDFSize {
			return nil, fmt.Errorf("%s: file exceeds 5 MB limit", file.Filename)
		}
		incomingTotal += file.Size
	}
	if existingTotal+incomingTotal > maxImagesTotalSize {
		return nil, fmt.Errorf("total documentation size exceeds 10 MB limit (existing: %d bytes)", existingTotal)
	}

	created := make([]entity.Attachment, 0, len(files))
	for _, file := range files {
		attachment, err := u.uploader.SaveImage(documentationDir, file)
		if err != nil {
			u.cleanupDocumentation(ctx, created)
			return nil, err
		}
		attachment.AttachmentType = "images"
		attachment.VisitRequestID = requestID
		if err := u.store.CreateAttachment(ctx, attachment); err != nil {
			u.cleanupDocumentation(ctx, created)
			return nil, err
		}
		created = append(created, *attachment)
	}

	return created, nil
}

func (u *VisitRequestUsecase) cleanupDocumentation(ctx context.Context, created []entity.Attachment) {
	for i := range created {
		attachment := &created[i]
		if err := u.store.DeleteAttachment(ctx, attachment); err != nil {
			u.logger.WithError(err).WithField("attachment_id", attachment.ID).Error("failed to delete documentation attachment record during cleanup")
			continue
		}
		if removeErr := u.uploader.DeleteFile(attachment.StorageKey); removeErr != nil {
			u.logger.WithError(removeErr).WithField("storage_key", attachment.StorageKey).Error("failed to remove documentation image file during cleanup")
		}
	}
}

// DeleteDocumentationImage removes a documentation image and its file,
// returning ErrDocumentationNotFound if absent.
func (u *VisitRequestUsecase) DeleteDocumentationImage(ctx context.Context, requestID uuid.UUID, attachmentID int64) error {
	attachment, err := u.store.FindAttachmentByID(ctx, requestID, attachmentID)
	if err != nil {
		return err
	}
	if attachment == nil || attachment.AttachmentType != "images" {
		return ErrDocumentationNotFound
	}
	if err := u.uploader.DeleteFile(attachment.StorageKey); err != nil {
		return fmt.Errorf("delete documentation image file: %w", err)
	}
	return u.store.DeleteAttachment(ctx, attachment)
}

// SaveDaftarAbsen stores the attendance list PDF for an approved request,
// returning ErrDaftarAbsenExists if one already exists.
func (u *VisitRequestUsecase) SaveDaftarAbsen(ctx context.Context, requestID uuid.UUID, file FileInput) (*entity.Attachment, error) {
	request, err := u.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if request.Status != "approved" {
		return nil, ErrArchiveRequestNotApproved
	}
	if existing, err := u.store.FindAttachment(ctx, requestID, "daftar_absen"); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, ErrDaftarAbsenExists
	}

	attachment, err := u.uploader.SavePDF("daftar_absen", file)
	if err != nil {
		return nil, err
	}
	attachment.VisitRequestID = requestID
	if err := u.store.CreateAttachment(ctx, attachment); err != nil {
		if removeErr := u.uploader.DeleteFile(attachment.StorageKey); removeErr != nil {
			u.logger.WithError(removeErr).WithField("storage_key", attachment.StorageKey).Error("failed to remove orphaned attendance list file")
		}
		return nil, err
	}
	return attachment, nil
}

// DeleteDaftarAbsen removes the attendance list and its file, returning
// ErrDaftarAbsenNotFound if absent.
func (u *VisitRequestUsecase) DeleteDaftarAbsen(ctx context.Context, requestID uuid.UUID) error {
	attachment, err := u.store.FindAttachment(ctx, requestID, "daftar_absen")
	if err != nil {
		return err
	}
	if attachment == nil {
		return ErrDaftarAbsenNotFound
	}
	if err := u.uploader.DeleteFile(attachment.StorageKey); err != nil {
		return fmt.Errorf("delete attendance list file: %w", err)
	}
	return u.store.DeleteAttachment(ctx, attachment)
}

// GetArchiveAttachment returns an approved request's archive attachment of
// the expected type, or an error if the request is not approved or the
// attachment is missing.
func (u *VisitRequestUsecase) GetArchiveAttachment(ctx context.Context, requestID uuid.UUID, attachmentID int64, expectedType string) (*entity.Attachment, error) {
	request, err := u.store.FindByID(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if request.Status != "approved" {
		return nil, ErrArchiveRequestNotApproved
	}

	attachment, err := u.store.FindAttachmentByID(ctx, requestID, attachmentID)
	if err != nil {
		return nil, err
	}
	if attachment == nil || attachment.AttachmentType != expectedType {
		return nil, ErrDocumentationNotFound
	}

	return attachment, nil
}

// ReplaceAttachmentInput identifies an admin replacement of a submitted visit
// request letter (surat_kunjungan or surat_tugas).
type ReplaceAttachmentInput struct {
	VisitRequestID  uuid.UUID
	AttachmentType  string
	AdministratorID int64
	File            FileInput
}

type attachmentAuditSnapshot struct {
	AttachmentType string `json:"attachment_type"`
	OriginalName   string `json:"original_name"`
	SizeBytes      int64  `json:"size_bytes"`
}

func isVisitLetterType(attachmentType string) bool {
	return attachmentType == "surat_kunjungan" || attachmentType == "surat_tugas"
}

// ReplaceRequestAttachment replaces an existing surat_kunjungan or surat_tugas
// PDF on a visit request. It validates and writes the new file before updating
// the database, deletes the old file only after persistence succeeds, and
// records an attachment_updated audit event.
func (u *VisitRequestUsecase) ReplaceRequestAttachment(ctx context.Context, input ReplaceAttachmentInput) (*entity.Attachment, error) {
	if !isVisitLetterType(input.AttachmentType) {
		return nil, ErrUnsupportedAttachmentType
	}
	if _, err := u.store.FindByID(ctx, input.VisitRequestID); err != nil {
		return nil, err
	}

	existing, err := u.store.FindAttachment(ctx, input.VisitRequestID, input.AttachmentType)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, ErrRequestAttachmentNotFound
	}

	saved, err := u.uploader.SavePDF(input.AttachmentType, input.File)
	if err != nil {
		return nil, err
	}

	oldStorageKey := existing.StorageKey
	prevJSON, _ := json.Marshal(attachmentAuditSnapshot{
		AttachmentType: existing.AttachmentType,
		OriginalName:   existing.OriginalName,
		SizeBytes:      existing.SizeBytes,
	})
	newJSON, _ := json.Marshal(attachmentAuditSnapshot{
		AttachmentType: input.AttachmentType,
		OriginalName:   saved.OriginalName,
		SizeBytes:      saved.SizeBytes,
	})

	existing.OriginalName = saved.OriginalName
	existing.StorageKey = saved.StorageKey
	existing.ContentType = saved.ContentType
	existing.SizeBytes = saved.SizeBytes
	existing.ChecksumSHA256 = saved.ChecksumSHA256

	if err := u.store.UpdateAttachment(ctx, existing); err != nil {
		u.removeOrphanFile(saved.StorageKey, "update attachment failure")
		return nil, err
	}
	if oldStorageKey != "" && oldStorageKey != saved.StorageKey {
		u.removeOrphanFile(oldStorageKey, "old attachment cleanup after replacement")
	}
	u.recordAttachmentAudit(ctx, input, prevJSON, newJSON)
	return existing, nil
}

func (u *VisitRequestUsecase) removeOrphanFile(storageKey, reason string) {
	if u.uploader == nil || storageKey == "" {
		return
	}
	if err := u.uploader.DeleteFile(storageKey); err != nil {
		u.logger.WithError(err).WithField("storage_key", storageKey).Warnf("failed to remove file (%s)", reason)
	}
}

func (u *VisitRequestUsecase) recordAttachmentAudit(
	ctx context.Context,
	input ReplaceAttachmentInput,
	prevValue, newValue json.RawMessage,
) {
	if u.auditor == nil {
		return
	}
	adminID := input.AdministratorID
	if err := u.auditor.Create(ctx, &entity.AuditEvent{
		VisitRequestID:  &input.VisitRequestID,
		AdministratorID: &adminID,
		ActorType:       "administrator",
		Action:          "attachment_updated",
		PreviousValue:   prevValue,
		NewValue:        newValue,
		OccurredAt:      time.Now().UnixMilli(),
	}); err != nil {
		u.logger.WithError(err).WithFields(logrus.Fields{
			"visit_request_id": input.VisitRequestID,
			"action":           "attachment_updated",
		}).Error("failed to create attachment audit event")
	}
}

// Reschedule updates a pending request's visit date and time in WITA and
// records a schedule_rescheduled audit event.
func (u *VisitRequestUsecase) Reschedule(ctx context.Context, input RescheduleInput) error {
	request, err := u.store.FindByID(ctx, input.VisitRequestID)
	if err != nil {
		return err
	}
	if request.Status != "pending" {
		return fmt.Errorf("only pending requests can be rescheduled")
	}
	previousValue, _ := json.Marshal(map[string]int64{
		"tanggal_kunjungan": request.TanggalKunjungan,
		"jam_kunjungan":     request.JamKunjungan,
	})
	newValue, _ := json.Marshal(map[string]int64{
		"tanggal_kunjungan": input.NewDate,
		"jam_kunjungan":     input.NewTime,
	})
	if err := u.store.UpdateSchedule(ctx, input.VisitRequestID, input.NewDate, input.NewTime); err != nil {
		return err
	}
	return u.auditor.Create(ctx, &entity.AuditEvent{
		VisitRequestID:  &input.VisitRequestID,
		AdministratorID: &input.AdministratorID,
		ActorType:       "administrator",
		Action:          "schedule_rescheduled",
		PreviousValue:   previousValue,
		NewValue:        newValue,
		OccurredAt:      time.Now().UnixMilli(),
	})
}

// UpdateStatus transitions a pending request to approved or rejected and
// records a status_changed audit event, rejecting invalid transitions.
func (u *VisitRequestUsecase) UpdateStatus(ctx context.Context, input UpdateStatusInput) error {
	visitRequest, err := u.store.FindByID(ctx, input.VisitRequestID)
	if err != nil {
		return err
	}

	previousStatus := visitRequest.Status
	if previousStatus != "pending" || (input.NewStatus != "approved" && input.NewStatus != "rejected") {
		return fmt.Errorf("status transition from %s to %s is not allowed", previousStatus, input.NewStatus)
	}
	if err := u.store.UpdateStatus(ctx, input.VisitRequestID, input.NewStatus); err != nil {
		return err
	}

	previousValue, _ := json.Marshal(map[string]string{"status": previousStatus})
	newValue, _ := json.Marshal(map[string]string{"status": input.NewStatus})
	if err := u.auditor.Create(ctx, &entity.AuditEvent{
		VisitRequestID:  &input.VisitRequestID,
		AdministratorID: &input.AdministratorID,
		ActorType:       "administrator",
		Action:          "status_changed",
		PreviousValue:   previousValue,
		NewValue:        newValue,
		OccurredAt:      time.Now().UnixMilli(),
	}); err != nil {
		return fmt.Errorf("create status change audit event: %w", err)
	}

	return nil
}

func (u *VisitRequestUsecase) generateUniqueToken(ctx context.Context) (string, error) {
	now := time.Now().In(model.WITATimeZone)
	datePrefix := fmt.Sprintf("SKP-%s-", now.Format("20060102"))

	for range maxTokenRetries {
		suffix, err := randomAlphanumeric(tokenSuffixLen)
		if err != nil {
			return "", fmt.Errorf("generate token suffix: %w", err)
		}

		token := datePrefix + suffix
		exists, err := u.store.TokenExists(ctx, token)
		if err != nil {
			return "", fmt.Errorf("check token exists: %w", err)
		}

		if !exists {
			return token, nil
		}
	}

	return "", fmt.Errorf("failed to generate unique token after %d attempts", maxTokenRetries)
}

func randomAlphanumeric(length int) (string, error) {
	alphabetLen := big.NewInt(int64(len(tokenAlphabet)))
	result := make([]byte, length)
	for i := range result {
		index, err := rand.Int(rand.Reader, alphabetLen)
		if err != nil {
			return "", err
		}

		result[i] = tokenAlphabet[index.Int64()]
	}

	return string(result), nil
}
