DO $$ BEGIN
    RAISE EXCEPTION '020 has no automatic rollback: restore the removed master history from a backup if needed.';
END $$;
