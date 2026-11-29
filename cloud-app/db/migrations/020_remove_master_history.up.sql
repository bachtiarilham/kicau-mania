BEGIN;

CREATE FUNCTION iam.revoke_deleted_user_sessions() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $$
BEGIN
    UPDATE iam.user_sessions
    SET revoked_at = CURRENT_TIMESTAMP
    WHERE user_id = NEW.id AND revoked_at IS NULL;
    RETURN NEW;
END;
$$;
REVOKE ALL ON FUNCTION iam.revoke_deleted_user_sessions() FROM PUBLIC;

CREATE TRIGGER users_revoke_deleted_sessions
AFTER UPDATE OF deleted_at ON iam.users
FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL)
EXECUTE FUNCTION iam.revoke_deleted_user_sessions();

DROP TRIGGER users_record_master ON iam.users;
DROP TRIGGER birds_record_master ON asset.birds;
DROP FUNCTION iam.record_user_master();
DROP FUNCTION asset.record_bird_master();
DROP TABLE iam.user_master_history, asset.bird_master_history;
DELETE FROM migration_ids.legacy WHERE entity IN ('iam.user_master_history', 'asset.bird_master_history');

COMMIT;
