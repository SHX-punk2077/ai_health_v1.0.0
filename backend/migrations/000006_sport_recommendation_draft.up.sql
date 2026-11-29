CREATE TABLE sport_recommendation_draft (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  config_id BIGINT UNSIGNED DEFAULT NULL,
  goal VARCHAR(30) NOT NULL,
  experience VARCHAR(20) NOT NULL,
  weekly_target TINYINT UNSIGNED NOT NULL,
  session_minutes SMALLINT UNSIGNED NOT NULL,
  risk_level TINYINT UNSIGNED NOT NULL,
  seek_medical_attention TINYINT(1) NOT NULL DEFAULT 0,
  summary VARCHAR(500) NOT NULL,
  plan JSON NOT NULL,
  warnings JSON DEFAULT NULL,
  symptom_flags JSON DEFAULT NULL,
  health_snapshot JSON DEFAULT NULL,
  rule_version VARCHAR(30) NOT NULL,
  status VARCHAR(20) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  expires_at DATETIME(3) NOT NULL,
  confirmed_at DATETIME(3) DEFAULT NULL,
  discarded_at DATETIME(3) DEFAULT NULL,
  PRIMARY KEY (id),
  KEY idx_sport_recommendation_draft_user_id (user_id, id),
  KEY idx_sport_recommendation_draft_user_status_expiry (user_id, status, expires_at),
  CONSTRAINT ck_sport_recommendation_draft_status CHECK (status IN ('PENDING','CONFIRMED','DISCARDED','EXPIRED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC
COMMENT='运动建议确认前草稿';

ALTER TABLE sport_recommendation
  ADD COLUMN source_draft_id BIGINT UNSIGNED DEFAULT NULL COMMENT '确认来源草稿ID',
  ADD UNIQUE KEY uk_sport_recommendation_source_draft (source_draft_id),
  ADD CONSTRAINT fk_sport_recommendation_source_draft FOREIGN KEY (source_draft_id)
    REFERENCES sport_recommendation_draft(id) ON DELETE RESTRICT ON UPDATE CASCADE;
