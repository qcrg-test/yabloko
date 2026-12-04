package main

import (
	"bytes"
	"crypto/sha256"
	"image/jpeg"
	"io/fs"
	"testing"
)

func TestPreparedEvidenceFiles(t *testing.T) {
	files, err := fs.Glob(sourceFiles, "assets/*.jpg")
	if err != nil || len(files) != 18 {
		t.Fatalf("fixture files: %v, %v", files, err)
	}
	seen := map[[32]byte]string{}
	for _, name := range files {
		raw, err := sourceFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		photo, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil || photo.Bounds().Dx() != 410 || photo.Bounds().Dy() != 410 {
			t.Fatalf("invalid prepared evidence %s: %v", name, err)
		}
		hash := sha256.Sum256(raw)
		if other, ok := seen[hash]; ok {
			t.Fatalf("source frames %s and %s are identical", other, name)
		}
		seen[hash] = name
	}
}
