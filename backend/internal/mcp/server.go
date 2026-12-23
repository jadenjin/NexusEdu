package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/storage"
	"nexusedu/backend/internal/service"
)

const (
	MCPServerVersion = "2.3.0"
	MCPUpdatedAt     = "2026-12-23"
	MCPChangelog     = "v2.3.0: 移除冗余 deduction_items 扣分项字段，聚焦考点/考点讲解/难度层次/大纲节点；增强变式题库多级匹配且无AI Key时不产出占位假题。"
)

// Server exposes a JSON-RPC 2.0 Model Context Protocol (MCP) HTTP endpoint (/mcp).
// Supports three full local-AI ingestion pipelines without spending server-side API quota:
//   0. Auto Version Check:   check_mcp_version (and GET /mcp/version)
//   1. Syllabus Import:      get_syllabus_import_spec  -> upload_syllabus (replacing syllabus auto-purges old question bank!)
//   2. Question Bank Import: get_question_bank_import_spec(grade, subject) -> upload_question_bank
//   3. Exam Paper Import:    get_paper_import_spec(grade, subject) -> local AI gets live syllabus, judges paper_type/question_type/knowledge_analysis/syllabus_node_ids -> upload_parsed_paper
type Server struct {
	db     *gorm.DB
	store  storage.Provider
	ai     *service.AIService
	engine *service.ReportEngine
}

func NewServer(db *gorm.DB, store storage.Provider, ai *service.AIService, engine *service.ReportEngine) *Server {
	return &Server{db: db, store: store, ai: ai, engine: engine}
}

// HandleVersion serves GET /mcp/version so both AI clients and the local stdio bridge can self-check & auto-update on every call.
func (s *Server) HandleVersion(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data": gin.H{
			"server_version":      MCPServerVersion,
			"updated_at":          MCPUpdatedAt,
			"tools_count":         11,
			"changelog":           MCPChangelog,
			"bridge_download_url": "/api/v1/sdk/mcp-bridge.mjs",
			"mcp_endpoint":        "/mcp",
		},
	})
}

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      any            `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
}

func (s *Server) HandleHTTP(c *gin.Context) {
	var req rpcRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"jsonrpc": "2.0", "error": gin.H{"code": -32700, "message": "parse error"}})
		return
	}

	switch req.Method {
	case "initialize":
		c.JSON(http.StatusOK, gin.H{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": gin.H{
				"protocolVersion": "2024-11-05",
				"serverInfo":      gin.H{"name": "nexusedu-mcp-server", "version": MCPServerVersion},
				"capabilities":    gin.H{"tools": gin.H{}},
				"instructions":    "重要：每次执行试卷、题库或大纲导入任务前，必须先调用 check_mcp_version 检查服务端最新版本号，并实时调用对应的 get_*_import_spec 获取最新字段规范与课程大纲，切勿沿用旧缓存格式！",
			},
		})

	case "tools/list":
		c.JSON(http.StatusOK, gin.H{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": gin.H{
				"tools": []gin.H{
					// --- Version Check (Always call first to stay up-to-date) ---
					{
						"name":        "check_mcp_version",
						"description": "【每次调用前必查】检查智枢教研 MCP 服务端最新版本号与规范变更日志；若本地版本落后，将提示自动刷新工具列表与最新规范。",
						"inputSchema": gin.H{
							"type": "object",
							"properties": gin.H{
								"client_version": gin.H{"type": "string", "description": "可选，本地当前记忆或桥接脚本版本号（如 2.2.0）"},
							},
						},
					},
					// --- Pipeline 1: Exam Paper Import (Mandatory Grade + Subject -> Returns Live Syllabus) ---
					{
						"name":        "get_paper_import_spec",
						"description": "【导入试卷第1步·必调】传入年级(grade)和学科(subject)，获取该年级该学科的完整课程大纲树、官方解析 Prompt 与标准 JSON Schema。本地 AI 将结合此大纲自主判断试卷类型(分班测/校内试卷/随堂测验)、题型与每题对应的 syllabus_node_ids，再调用 upload_parsed_paper 入库。",
						"inputSchema": gin.H{
							"type":     "object",
							"required": []string{"grade", "subject"},
							"properties": gin.H{
								"grade":   gin.H{"type": "string", "description": "必填，年级名称（三年级 / 四年级 / 五年级 / 六年级）"},
								"subject": gin.H{"type": "string", "description": "必填，学科名称（数学 / 语文 / 英语）"},
							},
						},
					},
					{
						"name":        "upload_parsed_paper",
						"description": "【导入试卷第2步】将本地 AI 根据 get_paper_import_spec 规范解析好的标准试卷 JSON（含自动判定的 paper_type、题型、syllabus_node_ids、扣分点、分班分数段与可选 base64 图片）校验并直接入库。",
						"inputSchema": service.PaperImportJSONSchema(),
					},
					// --- Pipeline 2: Syllabus Import (Replacing Syllabus Auto-Purges Old Question Bank) ---
					{
						"name":        "get_syllabus_import_spec",
						"description": "【导入课程大纲第1步】获取课程大纲导入的标准 JSON Schema、解析提示词以及当前系统可用的年级/学科/班型字典。",
						"inputSchema": gin.H{
							"type":       "object",
							"properties": gin.H{},
						},
					},
					{
						"name":        "upload_syllabus",
						"description": "【导入课程大纲第2步】将整理好的课程大纲 JSON 入库。注意：默认 replace_existing=true 且 clear_question_bank=true，替换该年级+学科大纲时会自动删除该年级+学科原有的旧题库，避免新旧大纲与题库冲突！",
						"inputSchema": service.SyllabusImportJSONSchema(),
					},
					// --- Pipeline 3: Standalone Question Bank Import ---
					{
						"name":        "get_question_bank_import_spec",
						"description": "【导入本地题库第1步】传入年级(grade)和学科(subject)，获取该年级学科的完整大纲节点、题库解析 Prompt 与标准 JSON Schema，便于本地 AI 将本地题库按大纲知识点归类后批量上传。",
						"inputSchema": gin.H{
							"type":     "object",
							"required": []string{"grade", "subject"},
							"properties": gin.H{
								"grade":   gin.H{"type": "string", "description": "必填，年级名称（三年级 / 四年级 / 五年级 / 六年级）"},
								"subject": gin.H{"type": "string", "description": "必填，学科名称（数学 / 语文 / 英语）"},
							},
						},
					},
					{
						"name":        "upload_question_bank",
						"description": "【导入本地题库第2步】将本地 AI 整理好的标准题库 JSON 批量导入独立题库（exam_question），自动挂载对应的 syllabus_node_ids 并保存 base64 图片。",
						"inputSchema": service.QuestionBankImportJSONSchema(),
					},
					// --- Query & Teaching Research Tools ---
					{
						"name":        "get_syllabus_tree",
						"description": "获取指定年级、科目（可选指定班型）的实时课程知识大纲树",
						"inputSchema": gin.H{
							"type": "object",
							"properties": gin.H{
								"grade":         gin.H{"type": "string", "description": "年级名称（如 四年级），与 grade_id 二选一"},
								"subject":       gin.H{"type": "string", "description": "学科名称（如 数学），与 subject_id 二选一"},
								"grade_id":      gin.H{"type": "integer"},
								"subject_id":    gin.H{"type": "integer"},
								"class_type_id": gin.H{"type": "integer", "description": "可选，不传则返回该年级该学科下所有班型的大纲树"},
							},
						},
					},
					{
						"name":        "search_questions",
						"description": "按大纲节点 ID 或关键词检索题库题目",
						"inputSchema": gin.H{
							"type": "object",
							"properties": gin.H{
								"node_id": gin.H{"type": "integer"},
								"keyword": gin.H{"type": "string"},
								"limit":   gin.H{"type": "integer"},
							},
						},
					},
					{
						"name":        "analyze_student_weakness",
						"description": "读取指定入学诊断记录的薄弱知识点与报告快照摘要",
						"inputSchema": gin.H{
							"type": "object",
							"properties": gin.H{
								"diagnostic_id": gin.H{"type": "integer"},
							},
							"required": []string{"diagnostic_id"},
						},
					},
					{
						"name":        "generate_variant_questions",
						"description": "针对指定题目执行“先库后AI”变式题推荐",
						"inputSchema": gin.H{
							"type": "object",
							"properties": gin.H{
								"question_id": gin.H{"type": "integer"},
							},
							"required": []string{"question_id"},
						},
					},
				},
			},
		})

	case "tools/call":
		name, _ := req.Params["name"].(string)
		args, _ := req.Params["arguments"].(map[string]any)
		out, err := s.callTool(name, args)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"error":   gin.H{"code": -32000, "message": err.Error()},
			})
			return
		}
		// Attach live MCP server version metadata to every tool response
		if m, ok := out.(map[string]any); ok {
			m["_mcp_version"] = MCPServerVersion
			if bridgeVer := c.GetHeader("X-Nexus-MCP-Bridge-Version"); bridgeVer != "" && bridgeVer != MCPServerVersion {
				m["_mcp_update_notice"] = fmt.Sprintf("检测到服务端已升级至 v%s（当前桥接 v%s），请刷新工具列表并使用最新规范。", MCPServerVersion, bridgeVer)
			}
		}
		text, _ := json.MarshalIndent(out, "", "  ")
		c.JSON(http.StatusOK, gin.H{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": gin.H{
				"content": []gin.H{{"type": "text", "text": string(text)}},
			},
		})

	default:
		c.JSON(http.StatusOK, gin.H{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   gin.H{"code": -32601, "message": "method not found: " + req.Method},
		})
	}
}

func (s *Server) callTool(name string, args map[string]any) (any, error) {
	switch name {
	case "check_mcp_version":
		clientVer, _ := args["client_version"].(string)
		upToDate := clientVer == "" || clientVer == MCPServerVersion
		action := "当前已是最新版本，请继续调用对应的 get_*_import_spec 获取最新大纲与字段规范。"
		if !upToDate {
			action = fmt.Sprintf("本地版本(%s)落后于服务端最新版本(%s)，请立即重新调用 tools/list 及对应 get_*_import_spec；若使用本地 stdio 桥接脚本，请从 /api/v1/sdk/mcp-bridge.mjs 下载覆盖更新。", clientVer, MCPServerVersion)
		}
		return map[string]any{
			"server_version":      MCPServerVersion,
			"client_version":      clientVer,
			"updated_at":          MCPUpdatedAt,
			"up_to_date":          upToDate,
			"update_required":     !upToDate,
			"changelog":           MCPChangelog,
			"bridge_download_url": "/api/v1/sdk/mcp-bridge.mjs",
			"action":              action,
		}, nil

	case "get_paper_import_spec":
		gName, _ := args["grade"].(string)
		sName, _ := args["subject"].(string)
		gID := toInt64(args["grade_id"])
		sID := toInt64(args["subject_id"])
		if gName == "" && gID == 0 {
			return nil, fmt.Errorf("导入试卷前必须先指定年级参数 grade（可选：三年级 / 四年级 / 五年级 / 六年级）")
		}
		if sName == "" && sID == 0 {
			return nil, fmt.Errorf("导入试卷前必须先指定学科参数 subject（可选：数学 / 语文 / 英语）")
		}
		syllabusCtx, err := service.BuildSyllabusContext(s.db, gID, gName, sID, sName)
		if err != nil {
			return nil, err
		}
		var classTypes []model.EduClassType
		_ = s.db.Order("sort_order ASC, id ASC").Find(&classTypes).Error

		return map[string]any{
			"grade":               syllabusCtx.Grade,
			"subject":             syllabusCtx.Subject,
			"class_types":         classTypes,
			"syllabus_node_count": syllabusCtx.NodeCount,
			"syllabus_text":       syllabusCtx.SyllabusText,
			"syllabus_tree":       syllabusCtx.ClassTypes,
			"prompt":              service.BuildPaperParsePromptWithSyllabus(syllabusCtx),
			"json_schema":         service.PaperImportJSONSchema(),
			"next_tool":           "upload_parsed_paper",
		}, nil

	case "upload_parsed_paper":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req service.StructuredPaperImportRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("试卷 JSON 结构不符合规范: %w", err)
		}
		var uid int64 = 1
		paper, err := service.ImportStructuredPaper(s.db, s.store, s.ai, req, &uid)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":          true,
			"paper_id":    paper.ID,
			"title":       paper.Title,
			"paper_type":  paper.PaperType,
			"total_score": paper.TotalScore,
			"message":     "试卷已成功入库，可在诊断端选择对应年级与学科立即使用",
		}, nil

	case "get_syllabus_import_spec":
		var grades []model.EduGrade
		var subjects []model.EduSubject
		var classTypes []model.EduClassType
		_ = s.db.Order("sort_order ASC, id ASC").Find(&grades).Error
		_ = s.db.Order("sort_order ASC, id ASC").Find(&subjects).Error
		_ = s.db.Order("sort_order ASC, id ASC").Find(&classTypes).Error
		return map[string]any{
			"prompt":      service.OfficialSyllabusImportPrompt,
			"json_schema": service.SyllabusImportJSONSchema(),
			"grades":      grades,
			"subjects":    subjects,
			"class_types": classTypes,
			"next_tool":   "upload_syllabus",
		}, nil

	case "upload_syllabus":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req service.StructuredSyllabusImportRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("大纲 JSON 结构不符合规范: %w", err)
		}
		var uid int64 = 1
		res, err := service.ImportStructuredSyllabus(s.db, req, &uid)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":                          true,
			"grade":                       res.Grade,
			"subject":                     res.Subject,
			"class_types_imported":        res.ClassTypesImported,
			"created_nodes_count":         res.CreatedNodesCount,
			"deleted_questions_count":     res.DeletedQuestionsCount,
			"kept_locked_questions_count": res.KeptLockedQuestions,
			"message":                     fmt.Sprintf("已更新 %s·%s 课程大纲（共写入 %d 个节点，同步清理旧题库 %d 题）", res.Grade, res.Subject, res.CreatedNodesCount, res.DeletedQuestionsCount),
		}, nil

	case "get_question_bank_import_spec":
		gName, _ := args["grade"].(string)
		sName, _ := args["subject"].(string)
		gID := toInt64(args["grade_id"])
		sID := toInt64(args["subject_id"])
		if gName == "" && gID == 0 {
			return nil, fmt.Errorf("导入题库前必须先指定年级参数 grade（可选：三年级 / 四年级 / 五年级 / 六年级）")
		}
		if sName == "" && sID == 0 {
			return nil, fmt.Errorf("导入题库前必须先指定学科参数 subject（可选：数学 / 语文 / 英语）")
		}
		syllabusCtx, err := service.BuildSyllabusContext(s.db, gID, gName, sID, sName)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"grade":               syllabusCtx.Grade,
			"subject":             syllabusCtx.Subject,
			"syllabus_node_count": syllabusCtx.NodeCount,
			"syllabus_text":       syllabusCtx.SyllabusText,
			"syllabus_tree":       syllabusCtx.ClassTypes,
			"prompt":              service.BuildQuestionBankPromptWithSyllabus(syllabusCtx),
			"json_schema":         service.QuestionBankImportJSONSchema(),
			"next_tool":           "upload_question_bank",
		}, nil

	case "upload_question_bank":
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		var req service.StructuredQuestionBankImportRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, fmt.Errorf("题库 JSON 结构不符合规范: %w", err)
		}
		var uid int64 = 1
		res, err := service.ImportStructuredQuestionBank(s.db, s.store, s.ai, req, &uid)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"ok":                    true,
			"grade":                 res.Grade,
			"subject":               res.Subject,
			"imported_count":        res.ImportedCount,
			"question_ids":          res.QuestionIDs,
			"deleted_old_count":     res.DeletedOldCount,
			"kept_locked_old_count": res.KeptLockedOldCount,
			"message":               fmt.Sprintf("已向 %s·%s 题库导入 %d 道题目", res.Grade, res.Subject, res.ImportedCount),
		}, nil

	case "get_syllabus_tree":
		gName, _ := args["grade"].(string)
		sName, _ := args["subject"].(string)
		gradeID := toInt64(args["grade_id"])
		subjectID := toInt64(args["subject_id"])
		classTypeID := toInt64(args["class_type_id"])
		if classTypeID > 0 && gradeID > 0 && subjectID > 0 {
			var nodes []model.EduSyllabusNode
			if err := s.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", gradeID, subjectID, classTypeID).
				Order("level ASC, sort_order ASC, id ASC").Find(&nodes).Error; err != nil {
				return nil, err
			}
			return nodes, nil
		}
		ctx, err := service.BuildSyllabusContext(s.db, gradeID, gName, subjectID, sName)
		if err != nil {
			return nil, err
		}
		return ctx, nil

	case "search_questions":
		nodeID := toInt64(args["node_id"])
		keyword, _ := args["keyword"].(string)
		limit := int(toInt64(args["limit"]))
		if limit <= 0 || limit > 50 {
			limit = 10
		}
		q := s.db.Model(&model.ExamQuestion{})
		if nodeID > 0 {
			q = q.Joins("JOIN exam_question_node_rel r ON r.question_id = exam_question.id").Where("r.node_id = ?", nodeID)
		}
		if keyword != "" {
			q = q.Where("LOWER(exam_question.stem_md) LIKE LOWER(?)", "%"+keyword+"%")
		}
		var list []model.ExamQuestion
		if err := q.Limit(limit).Order("exam_question.id DESC").Find(&list).Error; err != nil {
			return nil, err
		}
		return list, nil

	case "analyze_student_weakness":
		diagID := toInt64(args["diagnostic_id"])
		var rec model.BizDiagnosticRecord
		if err := s.db.First(&rec, diagID).Error; err != nil {
			return nil, err
		}
		return rec.ReportSnapshot, nil

	case "generate_variant_questions":
		qID := toInt64(args["question_id"])
		var src model.ExamQuestion
		if err := s.db.First(&src, qID).Error; err != nil {
			return nil, err
		}
		var rel struct {
			NodeID   int64
			NodeName string
		}
		_ = s.db.Table("exam_question_node_rel r").
			Select("r.node_id, n.name AS node_name").
			Joins("JOIN edu_syllabus_node n ON n.id = r.node_id").
			Where("r.question_id = ?", src.ID).First(&rel).Error
		var nid *int64
		if rel.NodeID > 0 {
			v := rel.NodeID
			nid = &v
		}
		return s.engine.RecommendVariant("diagnostic", 0, src, nid, rel.NodeName, 1), nil

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	default:
		return 0
	}
}
