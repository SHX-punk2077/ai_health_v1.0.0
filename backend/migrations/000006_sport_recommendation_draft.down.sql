-- Structural rollback only. Drops drafts and confirmed-source records; data loss is possible.
ALTER TABLE sport_recommendation DROP FOREIGN KEY fk_sport_recommendation_source_draft;
ALTER TABLE sport_recommendation DROP INDEX uk_sport_recommendation_source_draft;
ALTER TABLE sport_recommendation DROP COLUMN source_draft_id;
DROP TABLE sport_recommendation_draft;
