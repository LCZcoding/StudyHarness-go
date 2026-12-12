package materials

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

const (
	vectorDimensions  = 1024
	embedBatchSize    = 10
	minChunkChars     = 300
	maxChunkChars     = 1200
	chunkOverlapChars = 150
	snippetChars      = 200
)

// Source 记录当前用户召回的片段，以及提供给模型的上下文全文。
type Source struct {
	KnowledgeItemID *string  `json:"knowledgeItemId"`
	Title           *string  `json:"title"`
	ChunkSeq        *int     `json:"chunkSeq"`
	Snippet         string   `json:"snippet"`
	Score           *float64 `json:"score"`
	Content         string   `json:"-"`
}

// InitVector 沿用 Java 后端创建的向量表和索引，让已有向量可以继续按原模型检索。
func InitVector(ctx context.Context, app *platform.App) error {
	if !app.VectorEnabled {
		return nil
	}
	tx, err := app.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`select pg_advisory_xact_lock(hashtext('studyharness.vector_store'))`,
		`create extension if not exists vector`,
		`create table if not exists public.vector_store (
			id uuid primary key, content text, metadata json, embedding vector(1024)
		)`,
		`create index if not exists spring_ai_vector_index on public.vector_store using hnsw (embedding vector_cosine_ops)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Retrieve 只在当前用户的资料库中召回，按向量距离返回最多五个片段。
func Retrieve(ctx context.Context, app *platform.App, userID, query string) ([]Source, error) {
	if !app.VectorEnabled {
		return nil, nil
	}
	vectors, err := app.AI.Embed(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("expected one query embedding, received %d", len(vectors))
	}
	vector, err := vectorValue(vectors[0])
	if err != nil {
		return nil, err
	}
	rows, err := app.DB.QueryContext(ctx, `
		select metadata->>'knowledgeItemId', metadata->>'title',
		       case when json_typeof(metadata::json->'chunkSeq') = 'number' then metadata->>'chunkSeq' end,
		       coalesce(content, ''), 1 - (embedding <=> $2::text::vector)::real::double precision
		  from public.vector_store
		 where metadata->>'userId' = $1 and embedding <=> $2::text::vector < 1
		 order by embedding <=> $2::text::vector limit 5`, userID, vector)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sources := make([]Source, 0, 5)
	for rows.Next() {
		var source Source
		var chunkSeq *string
		if err := rows.Scan(&source.KnowledgeItemID, &source.Title, &chunkSeq, &source.Content, &source.Score); err != nil {
			return nil, err
		}
		if chunkSeq != nil {
			if seq, err := strconv.Atoi(*chunkSeq); err == nil {
				source.ChunkSeq = &seq
			}
		}
		source.Snippet = truncate(source.Content, snippetChars)
		if len(source.Snippet) < len(source.Content) {
			source.Snippet += "…"
		}
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sources, nil
}

type chunk struct {
	title string
	text  string
}

func indexSection(ctx context.Context, app *platform.App, id, userID, title, content string) error {
	chunks := embeddingChunks(title, content)
	vectors := make([]string, 0, len(chunks))
	for start := 0; start < len(chunks); start += embedBatchSize {
		batch := chunks[start:min(start+embedBatchSize, len(chunks))]
		texts := make([]string, len(batch))
		for i, ch := range batch {
			texts[i] = ch.text
		}
		embeddings, err := app.AI.Embed(ctx, texts)
		if err != nil {
			return err
		}
		if len(embeddings) != len(texts) {
			return fmt.Errorf("expected %d embeddings, received %d", len(texts), len(embeddings))
		}
		for _, embedding := range embeddings {
			value, err := vectorValue(embedding)
			if err != nil {
				return err
			}
			vectors = append(vectors, value)
		}
	}
	tx, err := app.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 向量化期间资料可能已被删除。先锁住仍存在的章节，再写向量，避免留下可召回的孤立内容。
	var exists string
	err = tx.QueryRowContext(ctx, `SELECT id FROM t_knowledge_item WHERE user_id=$1 AND id=$2 FOR KEY SHARE`,
		userID, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	for i, ch := range chunks {
		metadata, err := json.Marshal(struct {
			UserID          string `json:"userId"`
			Title           string `json:"title"`
			KnowledgeItemID string `json:"knowledgeItemId"`
			ChunkSeq        int    `json:"chunkSeq"`
		}{userID, ch.title, id, i})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			insert into public.vector_store (id, content, metadata, embedding)
			values (gen_random_uuid(), $1, $2::json, $3::text::vector)`, ch.text, string(metadata), vectors[i]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func deleteSectionVectors(ctx context.Context, tx *sql.Tx, user string, ids driver.Valuer) error {
	// Java 资料可能已建立向量，即使本次 Go 部署暂时关闭 RAG，也要清除这些向量。
	var available bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('public.vector_store') IS NOT NULL`).Scan(&available); err != nil || !available {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM public.vector_store
		WHERE metadata->>'userId'=$1 AND metadata->>'knowledgeItemId'=ANY($2::text[])`, user, ids)
	return err
}

func vectorValue(vector []float64) (string, error) {
	if len(vector) != vectorDimensions {
		return "", fmt.Errorf("embedding has %d dimensions, expected %d", len(vector), vectorDimensions)
	}
	text := make([]byte, 0, vectorDimensions*12)
	text = append(text, '[')
	for i, component := range vector {
		if math.IsNaN(component) || math.IsInf(component, 0) || math.Abs(component) > math.MaxFloat32 {
			return "", fmt.Errorf("embedding contains an invalid component")
		}
		if i != 0 {
			text = append(text, ',')
		}
		text = strconv.AppendFloat(text, component, 'g', -1, 32)
	}
	return string(append(text, ']')), nil
}

func embeddingChunks(title, content string) []chunk {
	var chunks []chunk
	for _, group := range groupSubsections(subsections(title, content)) {
		path := group[0].title
		parts := make([]string, len(group))
		for i, sub := range group {
			parts[i] = sub.text
			if i > 0 {
				name := sub.title
				if j := strings.LastIndex(name, " · "); j >= 0 {
					name = name[j+len(" · "):]
				}
				path += " + " + name
			}
		}
		for _, text := range cutEmbeddingText(strings.Join(parts, "\n\n")) {
			chunks = append(chunks, chunk{path, text})
		}
	}
	return chunks
}

func subsections(sectionTitle, content string) []chunk {
	lines := normalizedLines(content)
	hasH1 := hasHeading(lines, 1)
	var result []chunk
	var body strings.Builder
	var titles []string
	var levels []int
	inFence := false
	flush := func() {
		text := strings.TrimSpace(body.String())
		body.Reset()
		if text == "" {
			return
		}
		path := sectionTitle
		if len(titles) > 0 {
			parts := make([]string, 0, len(titles)+1)
			if !hasH1 {
				parts = appendDistinct(parts, strings.Split(sectionTitle, " · "))
			}
			parts = appendDistinct(parts, titles)
			path = strings.Join(parts, " · ")
		}
		result = append(result, chunk{path, text})
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
		} else if !inFence {
			if level := headingLevel(trimmed, 6); level > 0 {
				flush()
				for len(levels) > 0 && levels[len(levels)-1] >= level {
					levels = levels[:len(levels)-1]
				}
				titles = append(titles[:len(levels)], strings.TrimSpace(trimmed[level:]))
				levels = append(levels, level)
			}
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	flush()
	return result
}

func appendDistinct(parts, titles []string) []string {
	for _, title := range titles {
		if len(parts) == 0 || parts[len(parts)-1] != title {
			parts = append(parts, title)
		}
	}
	return parts
}

func groupSubsections(subs []chunk) [][]chunk {
	var groups [][]chunk
	var lengths []int
	for _, sub := range subs {
		n := len(groups)
		size := textLength(sub.text)
		if n == 0 || lengths[n-1] >= minChunkChars || lengths[n-1]+size > maxChunkChars {
			groups = append(groups, []chunk{sub})
			lengths = append(lengths, size)
			continue
		}
		groups[n-1] = append(groups[n-1], sub)
		lengths[n-1] += size
	}
	if n := len(groups); n > 1 && lengths[n-1] < minChunkChars && lengths[n-2]+lengths[n-1] <= maxChunkChars {
		groups[n-2] = append(groups[n-2], groups[n-1]...)
		groups = groups[:n-1]
	}
	return groups
}

func cutEmbeddingText(text string) []string {
	var pieces []string
	chars := []rune(text)
	for start := 0; start < len(chars); {
		rest := chars[start:]
		limit := runeLimit(rest, maxChunkChars)
		if limit < len(rest) {
			if end := lastSentenceEnd(rest[:limit], runeLimit(rest[:limit], maxChunkChars/2)); end > 0 {
				limit = end
			}
		}
		piece := strings.TrimSpace(string(rest[:limit]))
		if start > 0 {
			piece = stripLeadingHeadings(piece)
		}
		if piece != "" {
			pieces = append(pieces, piece)
		}
		if limit >= len(rest) {
			break
		}
		overlapStart := runeLimit(rest[:limit], runeLength(rest[:limit])-chunkOverlapChars)
		start += max(1, overlapStart)
	}
	return pieces
}

func stripLeadingHeadings(text string) string {
	for text != "" {
		line, rest, _ := strings.Cut(text, "\n")
		if headingLevel(strings.TrimSpace(line), 6) == 0 {
			break
		}
		text = strings.TrimSpace(rest)
	}
	return text
}
