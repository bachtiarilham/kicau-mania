DO $$
BEGIN
    RAISE EXCEPTION '027 requires restoring the pre-migration backup. Export any Seaweed S3 proof objects first.';
END $$;
