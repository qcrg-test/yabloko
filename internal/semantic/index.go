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
	if topK < 1 || topK > 100 || !valid(vector) {
		return nil, fmt.Errorf("invalid embedding query")
	}
	rows, err := i.DB.QueryContext(ctx, `SELECT version_id, 1.0 - vec_distance_cosine(vector, ?) AS score
		FROM task_embeddings WHERE model=? AND digest=? AND preprocessing=? AND dimension=? AND version_id<>?
		ORDER BY score DESC,version_id LIMIT ?`, pack(vector), i.Space.Model, i.Space.Digest, i.Space.Preprocessing, len(vector), version, topK)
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
