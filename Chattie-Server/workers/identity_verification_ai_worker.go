package workers

import (
	"context"
	"log"
	"time"

	"chattie-backend/repository"
	"chattie-backend/services"
)

type IdentityVerificationAIWorker struct {
	AdminRepo *repository.AdminRepository
	Storage   *services.UploadService
	Gemini    *services.GeminiService
	Events    *services.EventHandler
	Interval  time.Duration
	BatchSize int
}

func NewIdentityVerificationAIWorker(
	adminRepo *repository.AdminRepository,
	storage *services.UploadService,
	gemini *services.GeminiService,
	events *services.EventHandler,
) *IdentityVerificationAIWorker {
	return &IdentityVerificationAIWorker{
		AdminRepo: adminRepo,
		Storage:   storage,
		Gemini:    gemini,
		Events:    events,
		Interval:  time.Minute,
		BatchSize: 5,
	}
}

func (w *IdentityVerificationAIWorker) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(w.Interval)
		defer ticker.Stop()
		w.processBatch(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.processBatch(ctx)
			}
		}
	}()
}

func (w *IdentityVerificationAIWorker) processBatch(ctx context.Context) {
	if w.AdminRepo == nil || w.Storage == nil || w.Gemini == nil || !w.Gemini.Available() {
		return
	}
	settings, err := w.AdminRepo.GetIdentityVerificationAISettings(ctx)
	if err != nil {
		log.Printf("[KYC AI] Could not load auto-processing settings: %v", err)
		return
	}
	if !settings.AutoProcessEnabled {
		return
	}
	batchSize := w.BatchSize
	if batchSize < 1 {
		batchSize = 1
	}
	for i := 0; i < batchSize; i++ {
		if ctx.Err() != nil {
			return
		}
		input, err := w.AdminRepo.ClaimIdentityVerificationAIRequest(ctx, "")
		if err != nil {
			log.Printf("[KYC AI] Could not claim a verification request: %v", err)
			return
		}
		if input == nil {
			return
		}
		w.assess(ctx, input)
	}
}

func (w *IdentityVerificationAIWorker) assess(ctx context.Context, input *repository.IdentityVerificationAssessmentInput) {
	read := func(key string) ([]byte, string, error) {
		return w.Storage.ReadPrivateIdentityImage(ctx, key)
	}
	reference, referenceType, err := read(input.ReferenceImageKey)
	if err != nil {
		w.release(input.ID, err)
		return
	}
	pose, poseType, err := read(input.PoseImageKey)
	if err != nil {
		w.release(input.ID, err)
		return
	}
	idFront, idFrontType, err := read(input.IDFrontImageKey)
	if err != nil {
		w.release(input.ID, err)
		return
	}
	assessment, err := w.Gemini.AssessIdentityVerification(
		ctx, input.Instruction, reference, pose, idFront,
		referenceType, poseType, idFrontType,
	)
	if err != nil {
		w.release(input.ID, err)
		return
	}
	outcome, err := w.AdminRepo.SaveIdentityVerificationAssessment(
		ctx, "", input.ID, w.Gemini.ModelName(),
		repository.IdentityVerificationAssessmentResult{
			PoseMatched: assessment.PoseMatched,
			PoseScore:   assessment.PoseScore,
			FaceMatched: assessment.FaceMatched,
			FaceScore:   assessment.FaceScore,
			Feedback:    assessment.Feedback,
		},
	)
	if err != nil {
		log.Printf("[KYC AI] Could not save assessment for request %s: %v", input.ID, err)
		return
	}
	if outcome.AutoApproved {
		log.Printf("[KYC AI] Automatically approved verification request %s at the configured score threshold.", input.ID)
		if w.Events != nil {
			w.Events.ProcessEvent(ctx, services.AppEvent{
				RecipientID: input.UserID,
				WSEventType: "PROFILE_VERIFIED",
				WSPayload: map[string]string{
					"title":   "Identity verified",
					"message": "Your identity verification was approved after an AI assessment.",
					"type":    "success",
				},
			})
		}
	}
}

func (w *IdentityVerificationAIWorker) release(requestID string, cause error) {
	log.Printf("[KYC AI] Could not assess verification request %s: %v", requestID, cause)
	if err := w.AdminRepo.ReleaseIdentityVerificationAIRequest(context.Background(), requestID); err != nil {
		log.Printf("[KYC AI] Could not release verification request %s for retry: %v", requestID, err)
	}
}
