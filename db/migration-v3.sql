-- V3：PDF / PowerPoint 原页阅读和 AI 批注。已有 V2 结构可重复执行本迁移。
BEGIN;

CREATE TABLE IF NOT EXISTS t_study_document (
    id          UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID         NOT NULL REFERENCES t_user(id),
    filename    VARCHAR(255) NOT NULL,
    format      VARCHAR(4)   NOT NULL CHECK (format IN ('PDF','PPT','PPTX')),
    page_count  INT          NOT NULL CHECK (page_count BETWEEN 1 AND 200),
    file_bytes  BYTEA        NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_study_document_user_time
    ON t_study_document(user_id, created_at DESC, id);

ALTER TABLE t_annotation DROP CONSTRAINT IF EXISTS t_annotation_target_type_check;
ALTER TABLE t_annotation ADD CONSTRAINT t_annotation_target_type_check
    CHECK (target_type IN ('SECTION','NOTE','DOCUMENT'));

ALTER TABLE t_ai_call DROP CONSTRAINT IF EXISTS t_ai_call_scene_check;
ALTER TABLE t_ai_call ADD CONSTRAINT t_ai_call_scene_check
    CHECK (scene IN ('CHAT','QUIZ_GENERATE','GRADE','HELP','SUMMARY','PRACTICE',
                     'NOTE_GENERATE','ANNOTATION','ANNOTATION_CHILD','ANNOTATION_VISION'));

COMMIT;
