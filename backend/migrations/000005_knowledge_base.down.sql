-- 000005_knowledge_base.down.sql
-- 回滚第六阶段 Step 1 的三张知识库表：先删有外键依赖的切片表，再删索引版本与文档表。
-- 只删除本迁移创建的对象，不触碰既有业务表与数据。

DROP TABLE IF EXISTS knowledge_chunk;
DROP TABLE IF EXISTS knowledge_index_version;
DROP TABLE IF EXISTS knowledge_document;
