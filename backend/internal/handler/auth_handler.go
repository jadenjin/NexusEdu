package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"nexusedu/backend/internal/config"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
)

type AuthHandler struct {
	db  *gorm.DB
	cfg config.Config
}

func NewAuthHandler(db *gorm.DB, cfg config.Config) *AuthHandler {
	return &AuthHandler{db: db, cfg: cfg}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入用户名和密码")
		return
	}
	var user model.SysUser
	if err := h.db.Where("username = ? AND status = 1", strings.TrimSpace(req.Username)).First(&user).Error; err != nil {
		response.Unauthorized(c, "用户名或密码错误")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		response.Unauthorized(c, "用户名或密码错误")
		return
	}
	now := time.Now()
	_ = h.db.Model(&user).Update("last_login_at", &now).Error

	token, err := middleware.GenerateToken(h.cfg.JWTSecret, user.ID, user.Username, user.RealName, user.Role)
	if err != nil {
		response.ServerError(c, "生成令牌失败")
		return
	}
	response.OK(c, gin.H{"token": token, "user": user})
}

func (h *AuthHandler) Me(c *gin.Context) {
	var user model.SysUser
	if err := h.db.First(&user, middleware.CurrentUserID(c)).Error; err != nil {
		response.Unauthorized(c, "用户不存在")
		return
	}
	response.OK(c, user)
}

// --- Dictionaries (Campus / Grade / Subject / ClassType) ---

func (h *AuthHandler) ListDictionaries(c *gin.Context) {
	var campuses []model.SysCampus
	var grades []model.EduGrade
	var subjects []model.EduSubject
	var classTypes []model.EduClassType

	_ = h.db.Order("id ASC").Find(&campuses).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&grades).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&subjects).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&classTypes).Error

	response.OK(c, gin.H{
		"campuses":    campuses,
		"grades":      grades,
		"subjects":    subjects,
		"class_types": classTypes,
	})
}

func (h *AuthHandler) CreateCampus(c *gin.Context) {
	var req model.SysCampus
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.BadRequest(c, "请填写校区名称与编码")
		return
	}
	if req.Code == "" {
		req.Code = strings.ToUpper(strings.ReplaceAll(req.Name, " ", "_"))
	}
	if err := h.db.Create(&req).Error; err != nil {
		response.BadRequest(c, "创建校区失败（名称或编码可能重复）")
		return
	}
	response.Created(c, req)
}

func (h *AuthHandler) UpdateCampus(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		Name    string `json:"name"`
		Code    string `json:"code"`
		Address string `json:"address"`
		Status  *int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	updates := map[string]any{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Code != "" {
		updates["code"] = req.Code
	}
	updates["address"] = req.Address
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.db.Model(&model.SysCampus{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		response.BadRequest(c, "更新校区失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *AuthHandler) DeleteCampus(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.SysCampus{}, id).Error; err != nil {
		response.BadRequest(c, "该校区已关联学员或诊断记录，无法直接删除（可改为停用）")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

func (h *AuthHandler) CreateGrade(c *gin.Context) {
	var req model.EduGrade
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.BadRequest(c, "请填写年级名称")
		return
	}
	if err := h.db.Create(&req).Error; err != nil {
		response.BadRequest(c, "创建年级失败（名称可能重复）")
		return
	}
	response.Created(c, req)
}

func (h *AuthHandler) UpdateGrade(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		Name      string `json:"name"`
		SortOrder *int   `json:"sort_order"`
		Status    *int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	updates := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.db.Model(&model.EduGrade{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		response.BadRequest(c, "更新年级失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *AuthHandler) DeleteGrade(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.EduGrade{}, id).Error; err != nil {
		response.BadRequest(c, "该年级已被大纲、题库或试卷引用，无法删除")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

func (h *AuthHandler) CreateSubject(c *gin.Context) {
	var req model.EduSubject
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.BadRequest(c, "请填写科目名称")
		return
	}
	if err := h.db.Create(&req).Error; err != nil {
		response.BadRequest(c, "创建科目失败（名称可能重复）")
		return
	}
	response.Created(c, req)
}

func (h *AuthHandler) UpdateSubject(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		Name      string `json:"name"`
		SortOrder *int   `json:"sort_order"`
		Status    *int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	updates := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.db.Model(&model.EduSubject{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		response.BadRequest(c, "更新科目失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *AuthHandler) DeleteSubject(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.EduSubject{}, id).Error; err != nil {
		response.BadRequest(c, "该科目已被大纲、题库或试卷引用，无法删除")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

func (h *AuthHandler) CreateClassType(c *gin.Context) {
	var req model.EduClassType
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		response.BadRequest(c, "请填写班型名称")
		return
	}
	if req.Code == "" {
		req.Code = strings.ToUpper(strings.ReplaceAll(req.Name, " ", "_"))
	}
	if req.BadgeColor == "" {
		req.BadgeColor = "#2563EB"
	}
	if err := h.db.Create(&req).Error; err != nil {
		response.BadRequest(c, "创建班型失败（名称或编码可能重复）")
		return
	}
	response.Created(c, req)
}

func (h *AuthHandler) UpdateClassType(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		Name        string `json:"name"`
		Code        string `json:"code"`
		BadgeColor  string `json:"badge_color"`
		Description string `json:"description"`
		SortOrder   *int   `json:"sort_order"`
		Status      *int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	updates := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if strings.TrimSpace(req.Code) != "" {
		updates["code"] = strings.TrimSpace(req.Code)
	}
	if strings.TrimSpace(req.BadgeColor) != "" {
		updates["badge_color"] = strings.TrimSpace(req.BadgeColor)
	}
	updates["description"] = req.Description
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.db.Model(&model.EduClassType{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		response.BadRequest(c, "更新班型失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *AuthHandler) DeleteClassType(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.EduClassType{}, id).Error; err != nil {
		response.BadRequest(c, "该班型已挂载大纲或分班规则，无法删除")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

// --- User Management (Admin only) ---

func (h *AuthHandler) ListUsers(c *gin.Context) {
	var users []model.SysUser
	_ = h.db.Order("id ASC").Find(&users).Error
	response.OK(c, users)
}

func (h *AuthHandler) CreateUser(c *gin.Context) {
	var req struct {
		Username        string `json:"username" binding:"required"`
		Password        string `json:"password" binding:"required"`
		RealName        string `json:"real_name" binding:"required"`
		Role            string `json:"role" binding:"required"`
		Phone           string `json:"phone"`
		DefaultCampusID *int64 `json:"default_campus_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请完整填写用户信息")
		return
	}
	if req.Role != "admin" && req.Role != "teacher" && req.Role != "consultant" {
		response.BadRequest(c, "角色仅支持 admin / teacher / consultant")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		response.ServerError(c, "密码加密失败")
		return
	}
	u := model.SysUser{
		Username:        strings.TrimSpace(req.Username),
		PasswordHash:    string(hash),
		RealName:        strings.TrimSpace(req.RealName),
		Role:            req.Role,
		Phone:           req.Phone,
		DefaultCampusID: req.DefaultCampusID,
		Status:          1,
	}
	if err := h.db.Create(&u).Error; err != nil {
		response.BadRequest(c, "创建用户失败（账号可能已存在）")
		return
	}
	response.Created(c, u)
}

func (h *AuthHandler) UpdateUser(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		RealName        string `json:"real_name"`
		Role            string `json:"role"`
		Phone           string `json:"phone"`
		Password        string `json:"password"`
		DefaultCampusID *int64 `json:"default_campus_id"`
		Status          *int16 `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	updates := map[string]any{}
	if req.RealName != "" {
		updates["real_name"] = req.RealName
	}
	if req.Role == "admin" || req.Role == "teacher" || req.Role == "consultant" {
		updates["role"] = req.Role
	}
	if req.Phone != "" {
		updates["phone"] = req.Phone
	}
	if req.DefaultCampusID != nil {
		updates["default_campus_id"] = req.DefaultCampusID
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.Password != "" {
		if hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost); err == nil {
			updates["password_hash"] = string(hash)
		}
	}
	if err := h.db.Model(&model.SysUser{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		response.BadRequest(c, "更新用户失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *AuthHandler) DeleteUser(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if id == middleware.CurrentUserID(c) {
		response.BadRequest(c, "不能删除当前正在登录的账号")
		return
	}
	if err := h.db.Delete(&model.SysUser{}, id).Error; err != nil {
		response.BadRequest(c, "删除用户失败")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}
