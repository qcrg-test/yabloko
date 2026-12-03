package semantic

import (
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math"

	_ "modernc.org/sqlite/vec"
)

type VectorSpace struct {
	Model         string
	Digest        string
	Preprocessing string
}

type Index struct {
	DB    *sql.DB
	Space VectorSpace
}

type Match struct {
	VersionID int64   `json:"version_id"`
	Score     float64 `json:"score"`
}

func (i Index) Put(ctx context.Context, version int64, textHash [32]byte, vector []float32) error {
	if i.Space.Model == "" || i.Space.Digest == "" || i.Space.Preprocessing == "" || !valid(vector) {
		return fmt.Errorf("invalid embedding or vector space")
	}
	_, err := i.DB.ExecContext(ctx, `INSERT INTO task_embeddings(version_id,text_hash,model,digest,preprocessing,dimension,vector)
		VALUES (?,?,?,?,?,?,?) ON CONFLICT(version_id,model,digest,preprocessing) DO UPDATE SET
		text_hash=excluded.text_hash,dimension=excluded.dimension,vector=excluded.vector`,
		version, textHash[:], i.Space.Model, i.Space.Digest, i.Space.Preprocessing, len(vector), pack(vector))
	return err
}

// Nearest returns evidence candidates. The decision engine checks trust and
// policy compatibility before acting on a candidate.
func (i Index) Nearest(ctx context.Context, version int64, vector []float32, topK int) ([]Match, error) {
	return i.nearest(ctx, version, vector, topK, "")
}

func (i Index) TrustedNearest(ctx context.Context, version int64, vector []float32, topK int, policy string) ([]Match, error) {
	if policy == "" {
		return nil, fmt.Errorf("trusted retrieval requires a policy version")
	}
	return i.nearest(ctx, version, vector, topK, policy)
}

func (i Index) nearest(ctx context.Context, version int64, vector []float32, topK int, policy string) ([]Match, error) {
	if topK < 1 || topK > 100 || !valid(vector) {
		return nil, fmt.Errorf("invalid embedding query")
	}
	query := `SELECT version_id, 1.0 - vec_distance_cosine(vector, ?) AS score
		FROM task_embeddings WHERE model=? AND digest=? AND preprocessing=? AND dimension=? AND version_id<>?`
	args := []any{pack(vector), i.Space.Model, i.Space.Digest, i.Space.Preprocessing, len(vector), version}
	if policy != "" {
		query += ` AND EXISTS (SELECT 1 FROM moderation_anchors a JOIN task_versions v ON v.id=a.version_id
			JOIN tasks t ON t.id=v.task_id AND t.current_version_id=v.id
			WHERE a.version_id=task_embeddings.version_id AND a.trusted=1 AND a.policy_version=?
			AND t.status IN ('PUBLISHED','COMPLETED'))`
		args = append(args, policy)
	}
	rows, err := i.DB.QueryContext(ctx, query+" ORDER BY score DESC,version_id LIMIT ?", append(args, topK)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Match, 0)
	for rows.Next() {
		var match Match
		if err := rows.Scan(&match.VersionID, &match.Score); err != nil {
			return nil, err
		}
		result = append(result, match)
	}
	return result, rows.Err()
}

func pack(vector []float32) []byte {
	packed := make([]byte, 0, len(vector)*4)
	for _, component := range vector {
		packed = binary.LittleEndian.AppendUint32(packed, math.Float32bits(component))
	}
	return packed
}
