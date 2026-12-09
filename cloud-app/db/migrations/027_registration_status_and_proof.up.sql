BEGIN;
SET LOCAL lock_timeout = '10s';

LOCK TABLE competition.registrations IN ACCESS EXCLUSIVE MODE;

DO $$
DECLARE invalid_ids text;
BEGIN
    SELECT string_agg(id::text, ', ' ORDER BY id) INTO invalid_ids
    FROM competition.registrations
    WHERE payment_proof IS NOT NULL OR payment_proof_mime IS NOT NULL;
    IF invalid_ids IS NOT NULL THEN
        RAISE EXCEPTION 'Registration proof must be migrated first. IDs: %', invalid_ids;
    END IF;

    SELECT string_agg(id::text, ', ' ORDER BY id) INTO invalid_ids
    FROM competition.registrations
    WHERE status <> 'CANCELLED' AND (
        (participant_status = 'DISQUALIFIED' AND payment_status <> 'VERIFIED')
        OR (status = 'PENDING_PAYMENT' AND payment_status = 'VERIFIED')
    );
    IF invalid_ids IS NOT NULL THEN
        RAISE EXCEPTION 'Incompatible registration statuses. IDs: %', invalid_ids;
    END IF;
END $$;

CREATE TYPE competition.registration_status AS ENUM (
    'PENDING_PAYMENT', 'PAYMENT_REJECTED', 'CONFIRMED', 'DISQUALIFIED', 'CANCELLED'
);

DROP INDEX competition.registrations_confirmed_gantangan_uidx;
ALTER TABLE competition.registrations
    ADD COLUMN next_status competition.registration_status;
UPDATE competition.registrations
    SET next_status = (
        CASE
            WHEN status = 'CANCELLED' THEN 'CANCELLED'
            WHEN participant_status = 'DISQUALIFIED' THEN 'DISQUALIFIED'
            WHEN status = 'CONFIRMED' THEN 'CONFIRMED'
            WHEN payment_status = 'REJECTED' THEN 'PAYMENT_REJECTED'
            ELSE 'PENDING_PAYMENT'
        END::competition.registration_status
    );
ALTER TABLE competition.registrations
    DROP COLUMN status,
    DROP COLUMN payment_status,
    DROP COLUMN participant_status,
    DROP COLUMN payment_proof,
    DROP COLUMN payment_proof_mime,
    ADD COLUMN payment_proof_url text;
ALTER TABLE competition.registrations RENAME COLUMN next_status TO status;
ALTER TABLE competition.registrations
    ALTER COLUMN status SET DEFAULT 'PENDING_PAYMENT',
    ALTER COLUMN status SET NOT NULL,
    ADD CONSTRAINT registrations_payment_proof_url_check
        CHECK (payment_proof_url IS NULL OR payment_proof_url ~ '^s3://[^/]+/registration-proofs/[^?#]+$'),
    ADD CONSTRAINT registrations_verification_check CHECK (
        status = 'CANCELLED' OR (status IN ('CONFIRMED', 'DISQUALIFIED')) = (verified_at IS NOT NULL)
    ),
    ADD CONSTRAINT registrations_disqualification_check CHECK (
        (status <> 'DISQUALIFIED' AND disqualification_reason IS NULL AND disqualified_at IS NULL)
        OR (status IN ('DISQUALIFIED', 'CANCELLED') AND
            disqualification_reason IS NOT NULL AND btrim(disqualification_reason) <> '' AND disqualified_at IS NOT NULL)
    );

CREATE UNIQUE INDEX registrations_confirmed_gantangan_uidx
    ON competition.registrations(round_id, gantangan_id)
    WHERE status IN ('CONFIRMED', 'DISQUALIFIED') AND NOT is_deleted;

COMMIT;
