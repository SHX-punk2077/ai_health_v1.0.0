-- 000004_sport_recommendation.down.sql
-- 先删除引用配置的建议历史，再删除配置。
DROP TABLE IF EXISTS sport_recommendation;
DROP TABLE IF EXISTS sport_user_config;
