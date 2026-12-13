-- 仅首次升级时导入旧笔记，不能在重启时重新收藏用户已移除的消息。
CREATE TABLE IF NOT EXISTS t_note_folder (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES t_user(id),
    name VARCHAR(80) NOT NULL,
    UNIQUE(user_id,name)
);
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid='t_message'::regclass
                   AND attname='note_saved' AND NOT attisdropped) THEN
        ALTER TABLE t_message
            ADD COLUMN note_saved BOOLEAN NOT NULL DEFAULT false,
            ADD COLUMN note_content TEXT,
            ADD COLUMN note_title VARCHAR(120) NOT NULL DEFAULT '',
            ADD COLUMN note_folder_id BIGINT REFERENCES t_note_folder(id) ON DELETE SET NULL;
        UPDATE t_message SET note_saved=true, note_content=content WHERE type='NOTE';
    END IF;
END $$;

-- 遇到不完整的手工升级时，阻止新服务带着缺失的列启动。
SELECT id, user_id, name FROM t_note_folder LIMIT 0;
SELECT note_saved, note_content, note_title, note_folder_id FROM t_message LIMIT 0;
