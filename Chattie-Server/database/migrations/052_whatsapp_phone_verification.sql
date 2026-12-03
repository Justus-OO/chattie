BEGIN;

ALTER TABLE auth_verification_codes
    DROP CONSTRAINT IF EXISTS auth_verification_codes_purpose_check,
    DROP CONSTRAINT IF EXISTS auth_verification_codes_channel_check,
    ADD COLUMN IF NOT EXISTS target_value VARCHAR(32),
    ADD COLUMN IF NOT EXISTS verified_at TIMESTAMP WITH TIME ZONE;

ALTER TABLE auth_verification_codes
    ADD CONSTRAINT auth_verification_codes_purpose_check
        CHECK (purpose IN ('login_2fa', 'enable_2fa', 'disable_2fa', 'password_reset', 'phone_verification')),
    ADD CONSTRAINT auth_verification_codes_channel_check
        CHECK (channel IN ('email', 'sms', 'whatsapp'));

WITH duplicate_verified_phone_numbers AS (
    SELECT phone_number
    FROM user_profiles
    WHERE phone_verified_at IS NOT NULL AND NULLIF(BTRIM(phone_number), '') IS NOT NULL
    GROUP BY phone_number
    HAVING COUNT(*) > 1
)
UPDATE user_profiles
SET phone_verified_at = NULL
WHERE phone_number IN (SELECT phone_number FROM duplicate_verified_phone_numbers);

CREATE UNIQUE INDEX IF NOT EXISTS user_profiles_verified_phone_unique_idx
    ON user_profiles (phone_number)
    WHERE phone_verified_at IS NOT NULL AND NULLIF(BTRIM(phone_number), '') IS NOT NULL;

CREATE INDEX IF NOT EXISTS auth_verification_codes_phone_target_idx
    ON auth_verification_codes (target_value, created_at DESC)
    WHERE purpose = 'phone_verification';

COMMIT;
