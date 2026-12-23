package config

import "os"

// Config holds all runtime settings loaded from environment variables.
type Config struct {
	ServerPort       string
	DBDriver         string // postgres | mysql
	DatabaseURL      string
	JWTSecret        string
	UploadDir        string
	PublicUploadBase string
	StaticDir        string // Optional pre-built React dist directory served directly by Go

	// Standalone paper-parser microservice URL (if empty, runs embedded in-process)
	ParserServiceURL string
	OCREndpoint      string
	OCRAPIKey        string
	VisionBaseURL    string
	VisionAPIKey     string
	VisionModel      string

	// OpenAI-compatible LLM settings for AI classification & variant generation
	AIBaseURL string
	AIAPIKey  string
	AIModel   string

	// Auto-run SQL migration files on startup (great for Docker Compose / dev)
	MigrationsDir string
}

func Load() Config {
	return Config{
		ServerPort:       getEnv("SERVER_PORT", "8080"),
		DBDriver:         getEnv("DB_DRIVER", "postgres"),
		DatabaseURL:      getEnv("DATABASE_URL", "postgres://nexusedu:nexusedu123@localhost:5432/nexusedu?sslmode=disable"),
		JWTSecret:        getEnv("JWT_SECRET", "nexusedu-dev-jwt-secret-change-in-prod"),
		UploadDir:        getEnv("UPLOAD_DIR", "./data/uploads"),
		PublicUploadBase: getEnv("PUBLIC_UPLOAD_BASE", "/uploads"),
		StaticDir:        os.Getenv("STATIC_DIR"),

		ParserServiceURL: os.Getenv("PARSER_SERVICE_URL"),
		OCREndpoint:      os.Getenv("OCR_ENDPOINT"),
		OCRAPIKey:        os.Getenv("OCR_API_KEY"),
		VisionBaseURL:    getEnv("VISION_BASE_URL", os.Getenv("AI_BASE_URL")),
		VisionAPIKey:     getEnv("VISION_API_KEY", os.Getenv("AI_API_KEY")),
		VisionModel:      getEnv("VISION_MODEL", "gpt-4o-mini"),

		AIBaseURL: getEnv("AI_BASE_URL", "https://api.openai.com/v1"),
		AIAPIKey:  os.Getenv("AI_API_KEY"),
		AIModel:   getEnv("AI_MODEL", "gpt-4o-mini"),

		MigrationsDir: getEnv("MIGRATIONS_DIR", "./migrations"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
