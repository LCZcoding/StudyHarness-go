ALTER TABLE t_study_document ADD COLUMN IF NOT EXISTS reading_seconds bigint NOT NULL DEFAULT 0;
ALTER TABLE t_knowledge_document ADD COLUMN IF NOT EXISTS reading_seconds bigint NOT NULL DEFAULT 0;
ALTER TABLE t_study_page_text ADD COLUMN IF NOT EXISTS extraction text NOT NULL DEFAULT 'native';

CREATE TABLE IF NOT EXISTS t_study_guide (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES t_user(id) ON DELETE CASCADE,
  folder_id uuid,
  title varchar(160) NOT NULL,
  revision integer NOT NULL DEFAULT 1,
  complete boolean NOT NULL DEFAULT false,
  body jsonb NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (user_id,folder_id) REFERENCES t_material_folder(user_id,id)
);
CREATE INDEX IF NOT EXISTS study_guide_owner ON t_study_guide(user_id,updated_at DESC);
