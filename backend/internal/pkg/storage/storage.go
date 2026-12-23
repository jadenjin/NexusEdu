package storage

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
	"nexusedu/backend/internal/model"
)

// Provider abstracts asset storage so local disk can later be swapped to OSS/COS/S3/R2 cleanly.
type Provider interface {
	SaveBytes(db *gorm.DB, originalName, mimeType string, data []byte, uploadedBy *int64) (*model.SysMediaAsset, error)
}

type LocalStorage struct {
	RootDir    string
	PublicBase string
}

func NewLocalStorage(rootDir, publicBase string) *LocalStorage {
	_ = os.MkdirAll(rootDir, 0o755)
	return &LocalStorage{
		RootDir:    rootDir,
		PublicBase: strings.TrimRight(publicBase, "/"),
	}
}

func (l *LocalStorage) SaveBytes(db *gorm.DB, originalName, mimeType string, data []byte, uploadedBy *int64) (*model.SysMediaAsset, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty file content")
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	// Deduplicate across papers by SHA-256
	var existing model.SysMediaAsset
	if err := db.Where("sha256 = ?", hash).First(&existing).Error; err == nil {
		return &existing, nil
	}

	ext := extFromMimeOrName(mimeType, originalName)
	subDir := time.Now().Format("2006/01")
	storageKey := filepath.ToSlash(filepath.Join(subDir, hash+ext))
	fullPath := filepath.Join(l.RootDir, filepath.FromSlash(storageKey))

	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	if err := os.WriteFile(fullPath, data, 0o644); err != nil {
		return nil, fmt.Errorf("write upload file: %w", err)
	}

	width, height := 0, 0
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		width = cfg.Width
		height = cfg.Height
	}

	asset := &model.SysMediaAsset{
		SHA256:          hash,
		StorageProvider: "local",
		StorageKey:      storageKey,
		URL:             l.PublicBase + "/" + storageKey,
		OriginalName:    originalName,
		MimeType:        mimeType,
		FileSize:        int64(len(data)),
		Width:           width,
		Height:          height,
		UploadedBy:      uploadedBy,
	}
	if err := db.Create(asset).Error; err != nil {
		return nil, err
	}
	return asset, nil
}

func extFromMimeOrName(mimeType, name string) string {
	switch strings.ToLower(mimeType) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != "" {
		return ext
	}
	return ".bin"
}
