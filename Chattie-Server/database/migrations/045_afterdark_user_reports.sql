BEGIN;

ALTER TABLE ad_reports
    DROP CONSTRAINT IF EXISTS ad_reports_target_type_check;

ALTER TABLE ad_reports
    ADD CONSTRAINT ad_reports_target_type_check
    CHECK (target_type IN ('creator', 'user', 'post', 'message', 'live_session', 'comment'));

COMMIT;
