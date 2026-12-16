ALTER TABLE competition.events ADD COLUMN head_judge_id bigint REFERENCES iam.users(id);
