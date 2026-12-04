package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const adCreatorEarningHoldThresholdCents int64 = 1_000_000

func adCreatorEarningHoldReason(amountCents int64, payerHasQualifyingReports bool) string {
	if amountCents >= adCreatorEarningHoldThresholdCents {
		return "Creator earning meets or exceeds the KES 10,000 review threshold"
	}
	if payerHasQualifyingReports {
		return "Payer has substantiated or unresolved safety reports"
	}
	return ""
}

func recordADCreatorCredit(ctx context.Context, tx *sql.Tx, payerID, creatorID string, amountCents, transactionAmountCents int64, source, referenceID string) error {
	if amountCents <= 0 || transactionAmountCents <= 0 {
		return errors.New("creator earning amount must be positive")
	}

	var payerHasQualifyingReports bool
	if payerID != "" {
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM reports
				WHERE reported_id = $1
				  AND COALESCE(status, 'pending') IN ('pending', 'reviewed', 'resolved')
			)
		`, payerID).Scan(&payerHasQualifyingReports); err != nil {
			return fmt.Errorf("check payer safety reports: %w", err)
		}
	}

	holdReason := adCreatorEarningHoldReason(transactionAmountCents, payerHasQualifyingReports)
	if holdReason == "" {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO ad_wallets (user_id, available_balance_cents)
			VALUES ($1, $2)
			ON CONFLICT (user_id) DO UPDATE SET
				available_balance_cents = ad_wallets.available_balance_cents + EXCLUDED.available_balance_cents,
				updated_at = CURRENT_TIMESTAMP
		`, creatorID, amountCents)
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ad_wallets (user_id, pending_balance_cents)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET
			pending_balance_cents = ad_wallets.pending_balance_cents + EXCLUDED.pending_balance_cents,
			updated_at = CURRENT_TIMESTAMP
	`, creatorID, amountCents); err != nil {
		return err
	}
	if err := addADPendingEarning(ctx, tx, creatorID, source, amountCents); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ad_earnings_holds
			(payer_id, creator_id, source, reference_id, amount_cents, remaining_cents, transaction_amount_cents, reason)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, $5, $5, $6, $7)
	`, payerID, creatorID, source, referenceID, amountCents, transactionAmountCents, holdReason); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_id, admin_username, action, target_id, reason)
		VALUES (NULL, 'SYSTEM_AUTO', 'CREATOR_EARNING_HELD', $1, $2)
	`, creatorID, fmt.Sprintf("%s; source=%s; creator_amount_cents=%d; transaction_amount_cents=%d; payer_id=%s; reference_id=%s", holdReason, source, amountCents, transactionAmountCents, payerID, referenceID))
	return err
}
