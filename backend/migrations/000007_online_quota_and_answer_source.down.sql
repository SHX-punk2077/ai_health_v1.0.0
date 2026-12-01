-- PHASE30 rollback：仅删除本阶段新增列；不触碰其他业务列/数据。
ALTER TABLE ai_message
  DROP COLUMN answer_source;

ALTER TABLE sys_user
  DROP COLUMN online_deepseek_used;
