package syllabusimport

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// DraftNode represents a parsed tree node before persisting into edu_syllabus_node.
type DraftNode struct {
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Children    []*DraftNode `json:"children,omitempty"`
}

// ParseFile parses Markdown/TXT indentation lists, CSV hierarchy rows, or XLSX sheets into a tree.
func ParseFile(filename string, data []byte) ([]*DraftNode, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".md", ".txt":
		return ParseMarkdown(string(data)), nil
	case ".csv":
		return ParseCSV(data)
	case ".xlsx":
		return ParseXLSX(data)
	default:
		return nil, fmt.Errorf("不支持的大纲文件格式 %s（支持 .md / .txt / .csv / .xlsx）", ext)
	}
}

// ParseMarkdown converts headings (# / ## / ###) or indented bullet lists (- / * / spaces) into a tree.
func ParseMarkdown(text string) []*DraftNode {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var roots []*DraftNode
	type stackItem struct {
		depth int
		node  *DraftNode
	}
	var stack []stackItem

	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		depth, name := parseMarkdownLine(raw)
		if name == "" {
			continue
		}
		node := &DraftNode{Name: name}
		for len(stack) > 0 && stack[len(stack)-1].depth >= depth {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, node)
		} else {
			parent := stack[len(stack)-1].node
			parent.Children = append(parent.Children, node)
		}
		stack = append(stack, stackItem{depth: depth, node: node})
	}
	return roots
}

func parseMarkdownLine(raw string) (int, string) {
	trimmed := strings.TrimSpace(raw)
	// Heading style: # Chapter, ## Section
	if strings.HasPrefix(trimmed, "#") {
		level := 0
		for level < len(trimmed) && trimmed[level] == '#' {
			level++
		}
		return level - 1, strings.TrimSpace(trimmed[level:])
	}
	// Indentation list style
	expanded := strings.ReplaceAll(raw, "\t", "  ")
	spaces := len(expanded) - len(strings.TrimLeft(expanded, " "))
	depth := spaces / 2
	cleaned := strings.TrimLeft(trimmed, "-*+• ")
	return depth, strings.TrimSpace(cleaned)
}

// ParseCSV builds a hierarchy from columns: Level1, Level2, Level3, ...
func ParseCSV(data []byte) ([]*DraftNode, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	return buildTreeFromRows(rows), nil
}

// ParseXLSX reads the first worksheet from a pure-Go ZIP/XML .xlsx file.
func ParseXLSX(data []byte) ([]*DraftNode, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid xlsx archive: %w", err)
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}

	var sharedStrings []string
	if sf, ok := files["xl/sharedStrings.xml"]; ok {
		rc, err := sf.Open()
		if err == nil {
			var sst struct {
				SI []struct {
					T string `xml:"t"`
					R []struct {
						T string `xml:"t"`
					} `xml:"r"`
				} `xml:"si"`
			}
			if xml.NewDecoder(rc).Decode(&sst) == nil {
				for _, item := range sst.SI {
					if item.T != "" {
						sharedStrings = append(sharedStrings, item.T)
					} else {
						var sb strings.Builder
						for _, run := range item.R {
							sb.WriteString(run.T)
						}
						sharedStrings = append(sharedStrings, sb.String())
					}
				}
			}
			_ = rc.Close()
		}
	}

	sheetFile, ok := files["xl/worksheets/sheet1.xml"]
	if !ok {
		return nil, fmt.Errorf("sheet1.xml not found in xlsx")
	}
	rc, err := sheetFile.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	var sheet struct {
		Rows []struct {
			Cells []struct {
				Type string `xml:"t,attr"`
				Val  string `xml:"v"`
				IS   struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.NewDecoder(rc).Decode(&sheet); err != nil {
		return nil, err
	}

	var rows [][]string
	for _, row := range sheet.Rows {
		var cols []string
		for _, c := range row.Cells {
			val := strings.TrimSpace(c.Val)
			if c.Type == "s" {
				if idx, err := strconv.Atoi(val); err == nil && idx >= 0 && idx < len(sharedStrings) {
					val = sharedStrings[idx]
				}
			} else if c.Type == "inlineStr" {
				val = strings.TrimSpace(c.IS.T)
			}
			cols = append(cols, val)
		}
		rows = append(rows, cols)
	}
	return buildTreeFromRows(rows), nil
}

func buildTreeFromRows(rows [][]string) []*DraftNode {
	var roots []*DraftNode
	for rowIdx, row := range rows {
		if rowIdx == 0 && len(row) > 0 && (strings.Contains(row[0], "一级") || strings.Contains(row[0], "章节") || strings.Contains(strings.ToLower(row[0]), "level")) {
			continue // skip header row
		}
		curList := &roots
		for _, cell := range row {
			name := strings.TrimSpace(cell)
			if name == "" {
				continue
			}
			var found *DraftNode
			for _, n := range *curList {
				if n.Name == name {
					found = n
					break
				}
			}
			if found == nil {
				found = &DraftNode{Name: name}
				*curList = append(*curList, found)
			}
			curList = &found.Children
		}
	}
	return roots
}
