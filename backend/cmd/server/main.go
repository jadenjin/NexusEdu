package main

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"nexusedu/backend/internal/config"
	"nexusedu/backend/internal/handler"
	"nexusedu/backend/internal/mcp"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/pkg/storage"
	"nexusedu/backend/internal/service"
)

func main() {
	cfg := config.Load()

	// Connect database (MySQL 8 or PostgreSQL 16) with retry
	var db *gorm.DB
	var err error
	for attempt := 1; attempt <= 15; attempt++ {
		if strings.EqualFold(cfg.DBDriver, "mysql") {
			db, err = gorm.Open(mysql.Open(cfg.DatabaseURL), &gorm.Config{})
		} else {
			db, err = gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{})
		}
		if err == nil {
			break
		}
		slog.Warn("waiting for database...", "driver", cfg.DBDriver, "attempt", attempt, "error", err)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		slog.Error("failed to connect database", "driver", cfg.DBDriver, "error", err)
		os.Exit(1)
	}

	// Run SQL migrations & seed default demo users/data if tables do not exist yet
	runMigrationsIfNeeded(db, cfg.DBDriver, cfg.MigrationsDir)
	seedDefaultUsers(db)

	// Wire storage, parser client, AI service, report engine, and MCP server
	store := storage.NewLocalStorage(cfg.UploadDir, cfg.PublicUploadBase)
	parserClient := service.NewPaperParserClient(cfg, db, store)
	aiSvc := service.NewAIService(db, cfg)
	reportEngine := service.NewReportEngine(db, aiSvc)
	mcpServer := mcp.NewServer(db, store, aiSvc, reportEngine)

	authH := handler.NewAuthHandler(db, cfg)
	aiConfigH := handler.NewAIConfigHandler(db, cfg, aiSvc)
	mediaH := handler.NewMediaHandler(db, store)
	syllabusH := handler.NewSyllabusHandler(db, store)
	questionH := handler.NewQuestionHandler(db, aiSvc)
	paperH := handler.NewPaperHandler(db, store, aiSvc, parserClient, questionH)
	diagH := handler.NewDiagnosticHandler(db, reportEngine)
	quizH := handler.NewQuizHandler(db, reportEngine)
	analyticsH := handler.NewAnalyticsHandler(db)

	r := gin.Default()
	r.Use(middleware.CORS())

	// Static uploaded images (local storage mode)
	r.Static(cfg.PublicUploadBase, cfg.UploadDir)

	// Health & MCP endpoint
	r.GET("/api/v1/health", func(c *gin.Context) {
		response.OK(c, gin.H{
			"status":      "ok",
			"service":     "nexusedu-backend",
			"parser_mode": parserMode(cfg.ParserServiceURL),
		})
	})
	r.POST("/mcp", mcpServer.HandleHTTP)
	r.GET("/mcp/version", mcpServer.HandleVersion)
	r.GET("/api/v1/sdk/mcp-bridge.mjs", func(c *gin.Context) {
		candidates := []string{
			"/opt/nexusedu/sdk/mcp-local-bridge.mjs",
			filepath.Join("..", "sdk", "mcp-local-bridge.mjs"),
			filepath.Join("sdk", "mcp-local-bridge.mjs"),
		}
		for _, p := range candidates {
			if data, err := os.ReadFile(p); err == nil {
				c.Data(http.StatusOK, "application/javascript; charset=utf-8", data)
				return
			}
		}
		response.NotFound(c, "mcp-local-bridge.mjs 未找到")
	})

	// Public auth endpoint
	r.POST("/api/v1/auth/login", authH.Login)

	// Passwordless role-based API (X-Nexus-Role: admin | teacher | consultant; JWT still honored if present)
	api := r.Group("/api/v1", middleware.NoLoginRoleContext(cfg.JWTSecret))
	{
		api.GET("/auth/me", authH.Me)
		api.GET("/dictionaries", authH.ListDictionaries)

		// Official SDK / Local AI Import Specs & JSON Upload Endpoints (Paper / Syllabus / Question Bank)
		api.GET("/sdk/paper-spec", paperH.GetSDKSpec)
		api.POST("/sdk/papers/import", paperH.ImportStructuredJSON)
		api.GET("/sdk/syllabus-spec", paperH.GetSDKSyllabusSpec)
		api.POST("/sdk/syllabus/import", paperH.ImportSDKSyllabus)
		api.GET("/sdk/question-bank-spec", paperH.GetSDKQuestionBankSpec)
		api.POST("/sdk/questions/import", paperH.ImportSDKQuestionBank)

		// Read-only AI readiness status for teachers (exposes zero URL/Key/Model details)
		api.GET("/ai/status", middleware.RequireRoles("admin", "teacher"), aiConfigH.GetStatus)

		// Media image upload
		api.POST("/media/upload", middleware.RequireRoles("admin", "teacher"), mediaH.Upload)

		// Admin-only system configuration, AI model settings & global analytics dashboard
		admin := api.Group("", middleware.RequireRoles("admin"))
		{
			admin.GET("/settings/ai", aiConfigH.Get)
			admin.PUT("/settings/ai", aiConfigH.Update)
			admin.POST("/settings/ai/test", aiConfigH.Test)

			admin.POST("/campuses", authH.CreateCampus)
			admin.PUT("/campuses/:id", authH.UpdateCampus)
			admin.DELETE("/campuses/:id", authH.DeleteCampus)
			admin.POST("/grades", authH.CreateGrade)
			admin.PUT("/grades/:id", authH.UpdateGrade)
			admin.DELETE("/grades/:id", authH.DeleteGrade)
			admin.POST("/subjects", authH.CreateSubject)
			admin.PUT("/subjects/:id", authH.UpdateSubject)
			admin.DELETE("/subjects/:id", authH.DeleteSubject)
			admin.POST("/class-types", authH.CreateClassType)
			admin.PUT("/class-types/:id", authH.UpdateClassType)
			admin.DELETE("/class-types/:id", authH.DeleteClassType)
			admin.GET("/users", authH.ListUsers)
			admin.POST("/users", authH.CreateUser)
			admin.PUT("/users/:id", authH.UpdateUser)
			admin.DELETE("/users/:id", authH.DeleteUser)

			// Module 5: Admin Global Statistics Dashboard
			admin.GET("/analytics/dashboard", analyticsH.Dashboard)
			admin.GET("/analytics/nodes/:nodeId/campus-compare", analyticsH.CompareNodeAcrossCampuses)
		}

		// Teaching & Research routes (Admin + Teacher)
		teach := api.Group("", middleware.RequireRoles("admin", "teacher"))
		{
			// Module 1: Curriculum Knowledge Base & Syllabus Tree + Original Syllabus Image (Image Only)
			teach.GET("/syllabus/tree", syllabusH.GetTree)
			teach.POST("/syllabus/nodes", syllabusH.CreateNode)
			teach.PUT("/syllabus/nodes/:id", syllabusH.UpdateNode)
			teach.DELETE("/syllabus/nodes/:id", syllabusH.DeleteNode)
			teach.POST("/syllabus/import/preview", syllabusH.ImportPreview)
			teach.POST("/syllabus/import/confirm", syllabusH.ImportConfirm)
			teach.POST("/syllabus/image", syllabusH.UploadSyllabusImage)
			teach.DELETE("/syllabus/image", syllabusH.DeleteSyllabusImage)

			// Module 1: Question Bank & AI Auto-Classification
			teach.GET("/questions", questionH.List)
			teach.POST("/questions", questionH.Create)
			teach.PUT("/questions/:id", questionH.Update)
			teach.DELETE("/questions/:id", questionH.Delete)
			teach.POST("/questions/ai-classify", questionH.AIClassify)

			// Module 2: Exam Papers (Online parser kept for Quiz; Diagnostic/SchoolExam imported via SDK/MCP/JSON)
			teach.POST("/papers/parse", paperH.ParseUpload)
			teach.POST("/papers/import-confirm", paperH.ImportConfirm)
			teach.POST("/papers", paperH.Create)
			teach.PUT("/papers/:id", paperH.UpdatePaper)
			teach.DELETE("/papers/:id", paperH.DeletePaper)

			// Module 4: Classroom Quiz Score Rate Entry
			teach.POST("/quizzes", quizH.Create)
			teach.DELETE("/quizzes/:id", quizH.DeleteQuiz)
			teach.POST("/quizzes/:id/regenerate-report", quizH.RegenerateReport)
		}

		// Papers & Diagnostic Scoring accessible to all 3 roles (Consultant needs placement test papers & scoring!)
		api.GET("/syllabus/image", syllabusH.GetSyllabusImage)
		api.GET("/papers", paperH.List)
		api.GET("/papers/:id", paperH.Detail)
		api.GET("/students", diagH.ListStudents)
		api.POST("/students", diagH.CreateStudent)
		api.PUT("/students/:id", diagH.UpdateStudent)
		api.DELETE("/students/:id", diagH.DeleteStudent)
		api.GET("/diagnostics", diagH.ListDiagnostics)
		api.POST("/diagnostics", diagH.CreateDiagnostic)
		api.DELETE("/diagnostics/:id", diagH.DeleteDiagnostic)
		api.POST("/diagnostics/:id/generate-report", diagH.GenerateReport)
		api.GET("/diagnostics/:id/generate-stream", diagH.GenerateReportStream)
		api.GET("/diagnostics/:id/report", diagH.GetReport)
		api.PATCH("/diagnostics/:id/variants", diagH.UpdateReportVariants)
		api.PATCH("/diagnostics/:id/consultant-note", diagH.UpdateConsultantNote)

		api.GET("/quizzes", quizH.List)
		api.GET("/quizzes/:id/report", quizH.GetReport)
	}

	// Optional single-binary mode: serve pre-built React dist directly with SPA fallback
	if strings.TrimSpace(cfg.StaticDir) != "" {
		assetsDir := filepath.Join(cfg.StaticDir, "assets")
		if _, statErr := os.Stat(assetsDir); statErr == nil {
			r.Static("/assets", assetsDir)
		}
		indexFile := filepath.Join(cfg.StaticDir, "index.html")
		r.NoRoute(func(c *gin.Context) {
			p := c.Request.URL.Path
			if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/uploads/") || p == "/mcp" {
				response.NotFound(c, "接口不存在")
				return
			}
			c.File(indexFile)
		})
	}

	slog.Info("NexusEdu backend listening", "port", cfg.ServerPort, "db_driver", cfg.DBDriver, "parser_mode", parserMode(cfg.ParserServiceURL), "static_dir", cfg.StaticDir)
	if err := r.Run(":" + cfg.ServerPort); err != nil && err != http.ErrServerClosed {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func runMigrationsIfNeeded(db *gorm.DB, driver, dir string) {
	// Always ensure incremental tables & columns exist safely across both PostgreSQL & MySQL
	defer func() {
		if !db.Migrator().HasTable("sys_ai_config") {
			fname := "000003_ai_config.up.sql"
			if strings.EqualFold(driver, "mysql") {
				fname = "000003_ai_config_mysql.up.sql"
			}
			if sqlBytes, err := os.ReadFile(filepath.Join(dir, fname)); err == nil {
				if err := db.Exec(string(sqlBytes)).Error; err == nil {
					slog.Info("applied incremental migration", "file", fname)
				}
			}
		}
		// Safely add v2 columns (season, lecture_no, teacher_name, diag_kind, generate_variants)
		for _, col := range []string{"Season", "LectureNo"} {
			if !db.Migrator().HasColumn(&model.ExamPaper{}, col) {
				_ = db.Migrator().AddColumn(&model.ExamPaper{}, col)
			}
		}
		for _, col := range []string{"TeacherName", "DiagKind", "GenerateVariants"} {
			if !db.Migrator().HasColumn(&model.BizDiagnosticRecord{}, col) {
				_ = db.Migrator().AddColumn(&model.BizDiagnosticRecord{}, col)
			}
		}
		// Ensure edu_syllabus_image table exists for original curriculum syllabus poster images
		_ = db.AutoMigrate(&model.EduSyllabusImage{})
		// Ensure PostgreSQL exam_paper_paper_type_check permits 'school_exam'
		if !strings.EqualFold(driver, "mysql") {
			_ = db.Exec(`ALTER TABLE exam_paper DROP CONSTRAINT IF EXISTS exam_paper_paper_type_check`).Error
			_ = db.Exec(`ALTER TABLE exam_paper ADD CONSTRAINT exam_paper_paper_type_check CHECK (paper_type IN ('diagnostic', 'school_exam', 'quiz'))`).Error
		}
	}()

	if db.Migrator().HasTable("sys_user") {
		return
	}
	files := []string{"000001_init.up.sql", "000002_seed.sql"}
	if strings.EqualFold(driver, "mysql") {
		files = []string{"000001_init_mysql.up.sql", "000002_seed_mysql.sql"}
	}
	for _, fname := range files {
		full := filepath.Join(dir, fname)
		sqlBytes, err := os.ReadFile(full)
		if err != nil {
			slog.Warn("migration file not found", "file", full)
			continue
		}
		if err := db.Exec(string(sqlBytes)).Error; err != nil {
			slog.Error("failed executing migration", "file", fname, "error", err)
			return
		}
		slog.Info("applied migration", "file", fname)
	}
}

func seedDefaultUsers(db *gorm.DB) {
	var count int64
	if err := db.Model(&model.SysUser{}).Count(&count).Error; err != nil || count > 0 {
		return
	}
	defaults := []struct {
		Username string
		Password string
		RealName string
		Role     string
	}{
		{"admin", "Admin123!", "系统管理员", "admin"},
		{"teacher", "Teacher123!", "李教研老师", "teacher"},
		{"consultant", "Consultant123!", "王学管顾问", "consultant"},
	}
	for _, u := range defaults {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
		if err != nil {
			continue
		}
		_ = db.Create(&model.SysUser{
			Username:     u.Username,
			PasswordHash: string(hash),
			RealName:     u.RealName,
			Role:         u.Role,
			Status:       1,
		}).Error
	}
	slog.Info("seeded default accounts: admin / teacher / consultant")
}

func parserMode(url string) string {
	if strings.TrimSpace(url) != "" {
		return "remote-microservice (" + url + ")"
	}
	return "embedded-in-process"
}
