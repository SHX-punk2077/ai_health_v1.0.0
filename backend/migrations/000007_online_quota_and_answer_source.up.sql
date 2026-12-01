-- PHASE30：问安离线优先问答与在线咨询终身额度。
-- 只新增列，不改变既有主键、索引或历史数据。

ALTER TABLE sys_user
  ADD COLUMN online_deepseek_used TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '在线 DeepSeek 咨询累计次数（终身，0-3）';

ALTER TABLE ai_message
  ADD COLUMN answer_source VARCHAR(20) DEFAULT NULL COMMENT '回答来源：offline|online；历史消息为 NULL';
