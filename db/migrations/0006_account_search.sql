ALTER TABLE t_user ADD COLUMN IF NOT EXISTS email varchar(254);
CREATE UNIQUE INDEX IF NOT EXISTS t_user_email ON t_user(email) WHERE email IS NOT NULL;
CREATE TABLE IF NOT EXISTS t_study_page_text (
 document_id UUID NOT NULL REFERENCES t_study_document(id) ON DELETE CASCADE,
 page INTEGER NOT NULL,
 content TEXT NOT NULL,
 PRIMARY KEY(document_id,page)
);
