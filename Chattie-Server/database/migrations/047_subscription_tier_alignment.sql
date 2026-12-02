BEGIN;

UPDATE subscription_tiers
SET name = 'basic'
WHERE name = 'free';

UPDATE subscription_tiers
SET name = 'ultra'
WHERE name = 'vip';

UPDATE billing_plans
SET price = 8.00,
    monthly_breakdown = 8.00,
    save_percentage = 0,
    is_active = TRUE
WHERE tier_id = (SELECT id FROM subscription_tiers WHERE name = 'premium')
  AND duration_months = 1;

UPDATE billing_plans
SET price = 45.00,
    monthly_breakdown = 7.50,
    save_percentage = 6,
    is_active = TRUE
WHERE tier_id = (SELECT id FROM subscription_tiers WHERE name = 'premium')
  AND duration_months = 6;

UPDATE billing_plans
SET is_active = FALSE
WHERE tier_id = (SELECT id FROM subscription_tiers WHERE name = 'premium')
  AND duration_months NOT IN (1, 6);

INSERT INTO billing_plans (tier_id, duration_months, price, monthly_breakdown, save_percentage, is_popular, is_active)
SELECT id, 1, 12.00, 12.00, 0, FALSE, TRUE
FROM subscription_tiers
WHERE name = 'ultra'
ON CONFLICT (tier_id, duration_months) DO UPDATE
SET price = EXCLUDED.price,
    monthly_breakdown = EXCLUDED.monthly_breakdown,
    save_percentage = EXCLUDED.save_percentage,
    is_popular = EXCLUDED.is_popular,
    is_active = EXCLUDED.is_active;

INSERT INTO billing_plans (tier_id, duration_months, price, monthly_breakdown, save_percentage, is_popular, is_active)
SELECT id, 6, 70.00, 11.67, 3, TRUE, TRUE
FROM subscription_tiers
WHERE name = 'ultra'
ON CONFLICT (tier_id, duration_months) DO UPDATE
SET price = EXCLUDED.price,
    monthly_breakdown = EXCLUDED.monthly_breakdown,
    save_percentage = EXCLUDED.save_percentage,
    is_popular = EXCLUDED.is_popular,
    is_active = EXCLUDED.is_active;

UPDATE billing_plans
SET is_active = FALSE
WHERE tier_id = (SELECT id FROM subscription_tiers WHERE name = 'ultra')
  AND duration_months NOT IN (1, 6);

COMMIT;
