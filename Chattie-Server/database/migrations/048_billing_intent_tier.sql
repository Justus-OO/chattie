BEGIN;

ALTER TABLE billing_payment_intents
    ADD COLUMN IF NOT EXISTS tier_id INT;

UPDATE billing_payment_intents
SET tier_id = (SELECT id FROM subscription_tiers WHERE name = 'premium')
WHERE tier_id IS NULL;

ALTER TABLE billing_payment_intents
    ALTER COLUMN tier_id SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'billing_payment_intents_tier_id_fkey'
    ) THEN
        ALTER TABLE billing_payment_intents
            ADD CONSTRAINT billing_payment_intents_tier_id_fkey
            FOREIGN KEY (tier_id) REFERENCES subscription_tiers(id);
    END IF;
END $$;

UPDATE email_templates
SET subject = 'Your Chattie subscription is active',
    body_html = '<p class="email-eyebrow">{{.TierName}} IS ACTIVE</p><h1>Welcome, {{.Username}}!</h1><p>Your Chattie {{.TierName}} upgrade was successful.</p><p><strong>Plan duration:</strong> {{.Months}} month(s)</p>'
WHERE name = 'premium_welcome';

UPDATE email_templates
SET subject = 'Your Chattie subscription payment receipt',
    body_html = '<p class="email-eyebrow">PAYMENT RECEIPT</p><h1>Payment received</h1><p>Hello {{.Username}}, your {{.TierName}} payment was successful.</p><table class="email-details" role="presentation"><tr><td>Amount</td><td>{{.Currency}} {{.Amount}}</td></tr><tr><td>Plan</td><td>{{.TierName}} - {{.Months}} month(s)</td></tr><tr><td>Reference</td><td>{{.Reference}}</td></tr><tr><td>Payment date</td><td>{{.PaidAt}}</td></tr></table>'
WHERE name = 'premium_payment_receipt';

COMMIT;
