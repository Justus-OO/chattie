package workers

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"chattie-backend/repository"
	"chattie-backend/services"
)

type ADWithdrawalSubmissionWorker struct {
	Repo        *repository.ADFinanceRepository
	Mpesa       *services.MpesaGateway
	Paystack    *services.PaystackGateway
	Events      *services.EventHandler
	Interval    time.Duration
	Batch       int
	Concurrency int
}

func NewADWithdrawalSubmissionWorker(
	repo *repository.ADFinanceRepository,
	mpesa *services.MpesaGateway,
	paystack *services.PaystackGateway,
	events *services.EventHandler,
) *ADWithdrawalSubmissionWorker {
	return &ADWithdrawalSubmissionWorker{
		Repo:        repo,
		Mpesa:       mpesa,
		Paystack:    paystack,
		Events:      events,
		Interval:    5 * time.Second,
		Batch:       20,
		Concurrency: 4,
	}
}

func (w *ADWithdrawalSubmissionWorker) Start(ctx context.Context) {
	interval := w.Interval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	go func() {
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

func (w *ADWithdrawalSubmissionWorker) processBatch(ctx context.Context) {
	submissions, err := w.Repo.ClaimRequestedWithdrawals(ctx, w.Batch)
	if err != nil {
		log.Printf("[AFTER DARK PAYOUT WORKER] Could not claim queued withdrawals: %v", err)
		return
	}
	if len(submissions) == 0 {
		return
	}

	concurrency := w.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}
	semaphore := make(chan struct{}, concurrency)
	var workers sync.WaitGroup
	for _, submission := range submissions {
		workers.Add(1)
		go func(submission repository.ADWithdrawalSubmission) {
			defer workers.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				w.failNotStarted(submission)
				return
			}
			w.processWithdrawal(ctx, submission)
		}(submission)
	}
	workers.Wait()
}

func (w *ADWithdrawalSubmissionWorker) failNotStarted(withdrawal repository.ADWithdrawalSubmission) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := w.Repo.FailWithdrawalBeforeSubmission(ctx, withdrawal.ID, "Payout worker stopped before provider submission"); err != nil {
		log.Printf("[AFTER DARK PAYOUT WORKER] Could not release unsubmitted withdrawal %s during shutdown: %v", withdrawal.ID, err)
		return
	}
	w.notify(ctx, withdrawal, "failed", withdrawalStatusMessage("failed"))
}

func (w *ADWithdrawalSubmissionWorker) processWithdrawal(ctx context.Context, withdrawal repository.ADWithdrawalSubmission) {
	log.Printf("[AFTER DARK PAYOUT WORKER] Starting provider submission withdrawal=%s provider=%s", withdrawal.ID, withdrawal.Provider)
	callCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	providerReference, conversationID, err := w.submit(callCtx, withdrawal)
	cancel()
	if err != nil {
		w.recordSubmissionError(withdrawal, err)
		return
	}

	persistCtx, persistCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer persistCancel()
	if err := w.Repo.SetWithdrawalProvider(
		persistCtx,
		withdrawal.ID,
		withdrawal.Provider,
		providerReference,
		conversationID,
	); err != nil {
		log.Printf("[AFTER DARK PAYOUT WORKER] Provider accepted withdrawal %s but reference tracking failed: %v", withdrawal.ID, err)
		reason := "The provider accepted the payout, but its tracking reference could not be saved. Funds remain reserved; the payout will not be resubmitted."
		if markErr := w.Repo.MarkWithdrawalSubmissionUnknown(persistCtx, withdrawal.ID, reason); markErr != nil {
			log.Printf("[AFTER DARK PAYOUT WORKER] Could not mark withdrawal %s for reconciliation: %v", withdrawal.ID, markErr)
		}
		w.notify(persistCtx, withdrawal, "submission_unknown", "The payout provider is still confirming this request. Your funds remain reserved; the transfer will not be submitted a second time.")
		return
	}
	log.Printf(
		"[AFTER DARK PAYOUT WORKER] Provider accepted withdrawal=%s provider=%s provider_reference=%s conversation_id=%s",
		withdrawal.ID, withdrawal.Provider, providerReference, conversationID,
	)

	status, err := w.Repo.GetWithdrawalStatus(persistCtx, withdrawal.ID)
	if err != nil {
		log.Printf("[AFTER DARK PAYOUT WORKER] Could not read status for withdrawal %s after submission: %v", withdrawal.ID, err)
		return
	}
	w.notify(persistCtx, withdrawal, status, withdrawalStatusMessage(status))
}

func (w *ADWithdrawalSubmissionWorker) submit(
	ctx context.Context,
	withdrawal repository.ADWithdrawalSubmission,
) (string, string, error) {
	switch withdrawal.Provider {
	case "mpesa":
		if w.Mpesa == nil {
			return "", "", &services.PayoutNotSubmittedError{Err: errors.New("M-Pesa payouts are not configured")}
		}
		if err := w.Mpesa.ValidateB2CConfig(); err != nil {
			return "", "", &services.PayoutNotSubmittedError{Err: err}
		}
		phone, err := services.NormalizeMpesaPhone(withdrawal.AccountNumber)
		if err != nil {
			return "", "", &services.PayoutNotSubmittedError{Err: err}
		}
		transfer, err := w.Mpesa.SendB2C(ctx, phone, withdrawal.ID, withdrawal.PayoutAmountCents/100)
		if err != nil {
			return "", "", err
		}
		if strings.TrimSpace(transfer.OriginatorConversationID) == "" {
			return "", "", errors.New("M-Pesa accepted the payout without a tracking reference")
		}
		return transfer.OriginatorConversationID, transfer.ConversationID, nil
	case "paystack_bank", "paystack_mobile_money":
		if w.Paystack == nil || strings.TrimSpace(w.Paystack.SecretKey) == "" {
			return "", "", &services.PayoutNotSubmittedError{Err: errors.New("Paystack payouts are not configured")}
		}
		if withdrawal.AccountNumber == "" || withdrawal.AccountName == "" || withdrawal.BankCode == "" {
			return "", "", &services.PayoutNotSubmittedError{Err: errors.New("saved Paystack payout details are incomplete")}
		}
		recipientType := "bank"
		if withdrawal.Provider == "paystack_mobile_money" {
			recipientType = "mobile_money"
		}
		recipientCode, err := w.Paystack.CreateTransferRecipient(
			ctx,
			recipientType,
			withdrawal.AccountName,
			withdrawal.AccountNumber,
			withdrawal.BankCode,
		)
		if err != nil {
			return "", "", &services.PayoutNotSubmittedError{Err: err}
		}
		transfer, err := w.Paystack.InitiateTransfer(
			ctx,
			withdrawal.PayoutAmountCents,
			recipientCode,
			withdrawal.ID,
			"After Dark creator earnings payout",
		)
		if err != nil {
			return "", "", err
		}
		return transfer.Reference, "", nil
	default:
		return "", "", &services.PayoutNotSubmittedError{Err: errors.New("unsupported payout provider")}
	}
}

func (w *ADWithdrawalSubmissionWorker) recordSubmissionError(
	withdrawal repository.ADWithdrawalSubmission,
	submissionErr error,
) {
	persistCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	definitive := services.PayoutFailureIsDefinitive(submissionErr)
	log.Printf(
		"[AFTER DARK PAYOUT WORKER] Provider submission failed withdrawal=%s provider=%s definitive=%t error=%v",
		withdrawal.ID, withdrawal.Provider, definitive, submissionErr,
	)

	if definitive {
		if err := w.Repo.FailWithdrawalBeforeSubmission(persistCtx, withdrawal.ID, submissionErr.Error()); err != nil {
			log.Printf("[AFTER DARK PAYOUT WORKER] Could not reverse rejected withdrawal %s: %v (submission error: %v)", withdrawal.ID, err, submissionErr)
			reason := "The provider rejected the payout, but the account update failed. Funds remain reserved pending reconciliation."
			if markErr := w.Repo.MarkWithdrawalSubmissionUnknown(persistCtx, withdrawal.ID, reason); markErr != nil {
				log.Printf("[AFTER DARK PAYOUT WORKER] Could not mark withdrawal %s for reconciliation: %v", withdrawal.ID, markErr)
			}
			w.notify(persistCtx, withdrawal, "submission_unknown", withdrawalStatusMessage("submission_unknown"))
			return
		}
		w.notify(persistCtx, withdrawal, "failed", repository.WithdrawalFailureMessage(submissionErr.Error()))
		return
	}

	log.Printf("[AFTER DARK PAYOUT WORKER] Submission outcome is unknown for withdrawal %s; funds remain reserved: %v", withdrawal.ID, submissionErr)
	if err := w.Repo.MarkWithdrawalSubmissionUnknown(persistCtx, withdrawal.ID, submissionErr.Error()); err != nil {
		log.Printf("[AFTER DARK PAYOUT WORKER] Could not mark withdrawal %s for reconciliation: %v", withdrawal.ID, err)
	}
	w.notify(persistCtx, withdrawal, "submission_unknown", withdrawalStatusMessage("submission_unknown"))
}

func (w *ADWithdrawalSubmissionWorker) notify(
	ctx context.Context,
	withdrawal repository.ADWithdrawalSubmission,
	status string,
	message string,
) {
	if w.Events == nil {
		return
	}
	w.Events.ProcessEvent(ctx, services.AppEvent{
		RecipientID: withdrawal.UserID,
		WSEventType: "AFTER_DARK_PAYOUT_STATUS",
		WSPayload: map[string]interface{}{
			"withdrawal_id": withdrawal.ID,
			"status":        status,
			"amount_cents":  withdrawal.AmountCents,
			"message":       message,
		},
	})
}

func withdrawalStatusMessage(status string) string {
	switch status {
	case "processing":
		return "The payout provider accepted your request. Waiting for delivery confirmation."
	case "paid":
		return "Your payout has been confirmed as delivered."
	case "failed":
		return "The payout provider could not complete the transfer. Check your wallet for the returned funds."
	case "submission_unknown":
		return "The payout provider is still confirming this request. Your funds remain reserved; the transfer will not be submitted a second time."
	default:
		return "Your payout request is queued for processing."
	}
}
