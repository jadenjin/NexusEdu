package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"

	"nexusedu/paper-parser/pkg/parser"
)

func main() {
	port := getEnv("PARSER_PORT", "8081")
	baseCfg := parser.Config{
		EnableAIParse: true,
		ChatBaseURL:   os.Getenv("AI_BASE_URL"),
		ChatAPIKey:    os.Getenv("AI_API_KEY"),
		ChatModel:     os.Getenv("AI_MODEL"),
		OCREndpoint:   os.Getenv("OCR_ENDPOINT"),
		OCRAPIKey:     os.Getenv("OCR_API_KEY"),
		VisionBaseURL: os.Getenv("VISION_BASE_URL"),
		VisionAPIKey:  os.Getenv("VISION_API_KEY"),
		VisionModel:   os.Getenv("VISION_MODEL"),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "paper-parser"})
	})

	mux.HandleFunc("/v1/parse", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		// 32 MB upload limit for papers containing high-res images
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid multipart form: " + err.Error()})
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "missing file field"})
			return
		}
		defer file.Close()

		data, err := io.ReadAll(file)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "failed reading file"})
			return
		}

		reqCfg := baseCfg
		if v := r.Header.Get("X-AI-Base-URL"); v != "" {
			reqCfg.ChatBaseURL = v
			reqCfg.VisionBaseURL = v
		}
		if v := r.Header.Get("X-AI-API-Key"); v != "" {
			reqCfg.ChatAPIKey = v
			reqCfg.VisionAPIKey = v
		}
		if v := r.Header.Get("X-AI-Model"); v != "" {
			reqCfg.ChatModel = v
		}
		if v := r.Header.Get("X-AI-Vision-Model"); v != "" {
			reqCfg.VisionModel = v
		}

		res, err := parser.ParseFile(header.Filename, data, reqCfg)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	slog.Info("NexusEdu standalone paper-parser listening", "port", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		slog.Error("paper-parser exited", "error", err)
		os.Exit(1)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
