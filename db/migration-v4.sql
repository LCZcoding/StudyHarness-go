-- V4：资料文件夹和章节资料的稳定文档 ID。已有 V3 结构可重复执行本迁移。
BEGIN;

CREATE TABLE IF NOT EXISTS t_material_folder (
    id         UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID         NOT NULL REFERENCES t_user(id),
    name       VARCHAR(100) NOT NULL,
    UNIQUE (user_id, id),
    UNIQUE (user_id, name)
);

CREATE TABLE IF NOT EXISTS t_knowledge_document (
    id         UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID         NOT NULL REFERENCES t_user(id),
    title      VARCHAR(100) NOT NULL,
    folder_id  UUID,
    UNIQUE (user_id, id),
    UNIQUE (user_id, title),
    CONSTRAINT fk_knowledge_document_folder FOREIGN KEY (user_id, folder_id)
        REFERENCES t_material_folder(user_id, id)
);

ALTER TABLE t_knowledge_item ADD COLUMN IF NOT EXISTS document_id UUID;
ALTER TABLE t_knowledge_item DROP CONSTRAINT IF EXISTS fk_knowledge_item_document;
ALTER TABLE t_knowledge_item ADD CONSTRAINT fk_knowledge_item_document
    FOREIGN KEY (user_id, document_id) REFERENCES t_knowledge_document(user_id, id);

INSERT INTO t_knowledge_document (user_id, title)
SELECT DISTINCT user_id, coalesce(doc_title, title) FROM t_knowledge_item
WHERE document_id IS NULL
ON CONFLICT (user_id, title) DO NOTHING;

UPDATE t_knowledge_item ki SET document_id = doc.id
FROM t_knowledge_document doc
WHERE ki.document_id IS NULL AND doc.user_id = ki.user_id
    AND doc.title = coalesce(ki.doc_title, ki.title);

ALTER TABLE t_study_document ADD COLUMN IF NOT EXISTS folder_id UUID;
ALTER TABLE t_study_document DROP CONSTRAINT IF EXISTS fk_study_document_folder;
ALTER TABLE t_study_document ADD CONSTRAINT fk_study_document_folder
    FOREIGN KEY (user_id, folder_id) REFERENCES t_material_folder(user_id, id);

COMMIT;
