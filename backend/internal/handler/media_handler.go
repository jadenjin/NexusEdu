package handler

import (
	"io"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/pkg/storage"
)

type MediaHandler struct {
	db      *gorm.DB
	storage storage.Provider
}

func NewMediaHandler(db *gorm.DB, store storage.Provider) *MediaHandler {
	return &MediaHandler{db: db, storage: store}
}

func (h *MediaHandler) Upload(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请上传图片文件（字段名 file）")
		return
	}
	defer file.Close()

	if header.Size > 10<<20 {
		response.BadRequest(c, "单张图片不能超过 10MB")
		return
	}

	mimeType := header.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "image/png"
	}
	if !strings.HasPrefix(mimeType, "image/") {
		response.BadRequest(c, "仅支持上传图片格式（PNG/JPG/WEBP/GIF/SVG）")
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		response.BadRequest(c, "读取上传文件失败")
		return
	}

	uid := middleware.CurrentUserID(c)
	asset, err := h.storage.SaveBytes(h.db, header.Filename, mimeType, data, &uid)
	if err != nil {
		response.ServerError(c, "保存图片失败: "+err.Error())
		return
	}
	response.Created(c, asset)
}
