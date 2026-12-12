package platform

import (
	"context"
	"database/sql"
)

// LockLearningWrites 将同一账号的测验、复习和资料删除串行化，锁随事务结束释放。
func LockLearningWrites(ctx context.Context, tx *sql.Tx, userID string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, userID)
	return err
}

// LockAnnotationTarget 防止删除资料或批注时并发写入该目标的批注。
func LockAnnotationTarget(ctx context.Context, tx *sql.Tx, userID, targetType, targetID string) error {
	key := "annotation:" + userID + ":" + targetType + ":" + targetID
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, key)
	return err
}
