-- 000004_sport_recommendation.up.sql
-- 第五阶段运动建议模块：用户配置（一人一份）与建议历史（一人多条）。
-- 只新增表，不修改既有 sport_type / sport_info / sport_disease_detail 及历史 Migration。

CREATE TABLE sport_user_config (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '运动配置ID',
  user_id BIGINT UNSIGNED NOT NULL COMMENT '所属用户ID，一个用户一份当前配置',
  goal VARCHAR(30) NOT NULL COMMENT '运动目标：lose_weight/improve_endurance/general_health/improve_flexibility',
  experience VARCHAR(20) NOT NULL COMMENT '运动经验：none/beginner/intermediate/advanced',
  weekly_target TINYINT UNSIGNED NOT NULL DEFAULT 3 COMMENT '每周运动天数 1-7',
  session_minutes SMALLINT UNSIGNED NOT NULL DEFAULT 30 COMMENT '单次运动时长（分钟）10-120',
  preferred_type_ids JSON DEFAULT NULL COMMENT '偏好运动类型ID数组，最多5个',
  limitations VARCHAR(500) DEFAULT NULL COMMENT '用户明确填写的运动限制，不含完整病史',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3) COMMENT '更新时间',
  PRIMARY KEY (id),
  UNIQUE KEY uk_sport_user_config_user (user_id),
  CONSTRAINT fk_sport_user_config_user FOREIGN KEY (user_id) REFERENCES sys_user(id)
    ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC
COMMENT='用户当前运动配置';

CREATE TABLE sport_recommendation (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '运动建议ID',
  user_id BIGINT UNSIGNED NOT NULL COMMENT '所属用户ID',
  config_id BIGINT UNSIGNED DEFAULT NULL COMMENT '生成时的配置ID，配置删除后置NULL',
  goal VARCHAR(30) NOT NULL COMMENT '生成时的运动目标快照',
  experience VARCHAR(20) NOT NULL COMMENT '生成时的运动经验快照',
  weekly_target TINYINT UNSIGNED NOT NULL COMMENT '生成时的每周运动天数快照',
  session_minutes SMALLINT UNSIGNED NOT NULL COMMENT '生成时的单次时长快照',
  risk_level TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '风险等级：0未知，1低，2中，3高',
  seek_medical_attention TINYINT(1) NOT NULL DEFAULT 0 COMMENT '是否建议就医',
  summary VARCHAR(500) NOT NULL COMMENT '建议摘要，不构成医学诊断',
  plan JSON NOT NULL COMMENT '运动计划JSON',
  warnings JSON DEFAULT NULL COMMENT '异常提醒JSON，仅保存本次使用的必要信息',
  symptom_flags JSON DEFAULT NULL COMMENT '症状标记JSON',
  health_snapshot JSON DEFAULT NULL COMMENT '本次建议实际使用的健康指标快照，不保存完整档案或病史',
  rule_version VARCHAR(30) NOT NULL COMMENT '规则版本',
  generated_at DATETIME(3) NOT NULL COMMENT '建议生成时间',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '记录创建时间',
  PRIMARY KEY (id),
  KEY idx_sport_recommendation_user_generated (user_id, generated_at DESC, id DESC),
  KEY idx_sport_recommendation_config (config_id),
  CONSTRAINT fk_sport_recommendation_user FOREIGN KEY (user_id) REFERENCES sys_user(id)
    ON DELETE CASCADE ON UPDATE CASCADE,
  CONSTRAINT fk_sport_recommendation_config FOREIGN KEY (config_id) REFERENCES sport_user_config(id)
    ON DELETE SET NULL ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci ROW_FORMAT=DYNAMIC
COMMENT='用户运动建议历史快照';
