package vault

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tobischo/gokeepasslib/v3"
)

// MaxCSVImportBytes 是 CSV 导入的请求体上限（4 MiB）。
const MaxCSVImportBytes = 4 << 20

const csvHeader = "title,username,url,password,notes,group"

// 导入策略：skip 跳过同名条目，overwrite 覆盖同名字段，rename 另存为 "标题 (n)"。
const (
	CSVStrategySkip      = "skip"
	CSVStrategyOverwrite = "overwrite"
	CSVStrategyRename    = "rename"
)

var (
	ErrInvalidCSV      = errors.New("invalid csv")
	ErrInvalidStrategy = errors.New("invalid import strategy")
)

// ImportResult 汇总一次 CSV 导入的统计结果。
type ImportResult struct {
	Imported      int `json:"imported"`
	Skipped       int `json:"skipped"`
	Failed        int `json:"failed"`
	CreatedGroups int `json:"createdGroups"`
}

// ExportCSV 把全部条目导出为 CSV。group 列是相对根分组的路径，
// 根分组内条目为空字符串。includePassword 为 false 时 password 列留空。
// 所有字段都做 Excel 公式注入防护（危险前缀加单引号）。
func (db *DB) ExportCSV(w io.Writer, includePassword bool) error {
	if db.inner == nil {
		return ErrLocked
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(strings.Split(csvHeader, ",")); err != nil {
		return err
	}
	if root := db.inner.Content.Root; root != nil {
		// 约定首个子分组是 KDBX 根分组；其余顶层分组按各自名称作为路径起点。
		for i := range root.Groups {
			var base []string
			if i > 0 {
				base = []string{root.Groups[i].Name}
			}
			if err := writeCSVGroup(cw, &root.Groups[i], base, includePassword); err != nil {
				return err
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeCSVGroup(cw *csv.Writer, g *gokeepasslib.Group, path []string, includePassword bool) error {
	groupPath := strings.Join(path, "/")
	for i := range g.Entries {
		e := &g.Entries[i]
		password := ""
		if includePassword {
			password = e.GetPassword()
		}
		record := []string{
			csvSafe(e.GetContent("Title")),
			csvSafe(e.GetContent("UserName")),
			csvSafe(e.GetContent("URL")),
			csvSafe(password),
			csvSafe(e.GetContent("Notes")),
			csvSafe(groupPath),
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	for i := range g.Groups {
		childPath := append(append([]string{}, path...), g.Groups[i].Name)
		if err := writeCSVGroup(cw, &g.Groups[i], childPath, includePassword); err != nil {
			return err
		}
	}
	return nil
}

// csvSafe 给可能被表格软件当作公式的单元格加前导单引号。
func csvSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@':
		return "'" + s
	}
	return s
}

// csvUnescape 还原 csvSafe 加的防护前缀；其它内容原样返回。
func csvUnescape(s string) string {
	if len(s) >= 2 && s[0] == '\'' {
		switch s[1] {
		case '=', '+', '-', '@':
			return s[1:]
		}
	}
	return s
}

type csvRow struct {
	title, username, url, password, notes, group string
}

// ImportCSV 解析并导入 CSV。groupUUID 为空表示根分组；组列非空时优先按
// 路径查找（缺失的父级自动创建）。所有改动先在副本上完成，成功后只保存一次。
func (db *DB) ImportCSV(r io.Reader, strategy, groupUUID string) (ImportResult, error) {
	var result ImportResult
	if db.inner == nil {
		return result, ErrLocked
	}
	if strategy == "" {
		strategy = CSVStrategySkip
	}
	switch strategy {
	case CSVStrategySkip, CSVStrategyOverwrite, CSVStrategyRename:
	default:
		return result, ErrInvalidStrategy
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxCSVImportBytes+1))
	if err != nil {
		return result, err
	}
	if len(data) > MaxCSVImportBytes {
		return result, ErrTooLarge
	}
	rows, err := parseCSVRows(data)
	if err != nil {
		return result, err
	}
	if db.inner.Content.Root == nil || len(db.inner.Content.Root.Groups) == 0 {
		return result, ErrCorrupt
	}

	// 在深拷贝上操作：只有 Save 成功后才替换内存树，失败时原树未被触碰。
	prev := db.inner.Content.Root.Groups
	working := cloneGroups(prev)
	root := &working[0]

	var baseUUID *gokeepasslib.UUID
	if groupUUID != "" {
		id, err := parseUUID(groupUUID)
		if err != nil {
			return result, ErrNotFound
		}
		if findGroup(working, id) == nil {
			return result, ErrNotFound
		}
		baseUUID = &id
	}

	for _, row := range rows {
		title := csvUnescape(row.title)
		if strings.TrimSpace(title) == "" {
			result.Skipped++
			continue
		}
		// 每行重新解析目标分组：前面的 ensureGroupPath 可能让根分组切片扩容，
		// 跨行缓存的分组指针会失效。
		target := root
		if baseUUID != nil {
			target = findGroup(working, *baseUUID)
		}
		groupCol := strings.TrimSpace(csvUnescape(row.group))
		if groupCol != "" {
			var created int
			target, created = ensureGroupPath(root, groupCol)
			result.CreatedGroups += created
		}

		existing := findEntryByTitle(target, title)
		switch {
		case existing != nil && strategy == CSVStrategySkip:
			result.Skipped++
		case existing != nil && strategy == CSVStrategyOverwrite:
			setContent(existing, "UserName", csvUnescape(row.username), false)
			setContent(existing, "URL", csvUnescape(row.url), false)
			setContent(existing, "Password", csvUnescape(row.password), true)
			setContent(existing, "Notes", csvUnescape(row.notes), true)
			existing.Times.LastModificationTime = nowPtr()
			result.Imported++
		default:
			finalTitle := title
			if existing != nil {
				finalTitle = uniqueTitle(target, title)
			}
			entry := gokeepasslib.NewEntry()
			setContent(&entry, "Title", finalTitle, false)
			setContent(&entry, "UserName", csvUnescape(row.username), false)
			setContent(&entry, "URL", csvUnescape(row.url), false)
			setContent(&entry, "Password", csvUnescape(row.password), true)
			setContent(&entry, "Notes", csvUnescape(row.notes), true)
			target.Entries = append(target.Entries, entry)
			result.Imported++
		}
	}

	db.inner.Content.Root.Groups = working
	if err := db.Save(); err != nil {
		db.inner.Content.Root.Groups = prev
		return ImportResult{}, err
	}
	return result, nil
}

// parseCSVRows 解析表头与数据行；表头支持中英文别名，忽略 BOM。
func parseCSVRows(data []byte) ([]csvRow, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	// 允许列数不齐：缺失列按空值处理，多余列忽略。
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil || len(records) == 0 {
		return nil, ErrInvalidCSV
	}

	const (
		fieldTitle = iota
		fieldUsername
		fieldURL
		fieldPassword
		fieldNotes
		fieldGroup
		fieldCount
	)
	bom := string([]byte{0xEF, 0xBB, 0xBF})
	index := make(map[int]int)
	for i, raw := range records[0] {
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, bom)))
		field := -1
		switch name {
		case "title", "标题":
			field = fieldTitle
		case "username", "用户名", "user":
			field = fieldUsername
		case "url", "网址":
			field = fieldURL
		case "password", "密码":
			field = fieldPassword
		case "notes", "备注", "note":
			field = fieldNotes
		case "group", "分组":
			field = fieldGroup
		}
		if field >= 0 && field < fieldCount {
			if _, ok := index[field]; !ok {
				index[field] = i
			}
		}
	}

	rows := make([]csvRow, 0, len(records)-1)
	for _, record := range records[1:] {
		get := func(field int) string {
			i, ok := index[field]
			if !ok || i >= len(record) {
				return ""
			}
			return record[i]
		}
		rows = append(rows, csvRow{
			title:    get(fieldTitle),
			username: get(fieldUsername),
			url:      get(fieldURL),
			password: get(fieldPassword),
			notes:    get(fieldNotes),
			group:    get(fieldGroup),
		})
	}
	return rows, nil
}

// findEntryByTitle 在分组内按标题不区分大小写查找条目。
func findEntryByTitle(g *gokeepasslib.Group, title string) *gokeepasslib.Entry {
	for i := range g.Entries {
		if strings.EqualFold(g.Entries[i].GetContent("Title"), title) {
			return &g.Entries[i]
		}
	}
	return nil
}

// uniqueTitle 生成不冲突的 "标题 (2)"、"标题 (3)" …。
func uniqueTitle(g *gokeepasslib.Group, title string) string {
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s (%d)", title, n)
		if findEntryByTitle(g, candidate) == nil {
			return candidate
		}
	}
}

// ensureGroupPath 按 "/" 分隔的路径查找分组，缺失层级自动创建在根分组下。
func ensureGroupPath(root *gokeepasslib.Group, path string) (*gokeepasslib.Group, int) {
	parent := root
	created := 0
	for _, segment := range strings.Split(path, "/") {
		if segment == "" {
			continue
		}
		var child *gokeepasslib.Group
		for i := range parent.Groups {
			if parent.Groups[i].Name == segment {
				child = &parent.Groups[i]
				break
			}
		}
		if child == nil {
			g := gokeepasslib.NewGroup()
			g.Name = segment
			parent.Groups = append(parent.Groups, g)
			created++
			child = &parent.Groups[len(parent.Groups)-1]
		}
		parent = child
	}
	return parent, created
}

// cloneGroups 深拷贝分组树（保留 UUID 与时间戳），用于导入失败时回滚。
func cloneGroups(groups []gokeepasslib.Group) []gokeepasslib.Group {
	out := make([]gokeepasslib.Group, len(groups))
	for i := range groups {
		out[i] = cloneGroup(groups[i])
	}
	return out
}

func cloneGroup(g gokeepasslib.Group) gokeepasslib.Group {
	out := g
	out.Entries = make([]gokeepasslib.Entry, len(g.Entries))
	for i := range g.Entries {
		out.Entries[i] = cloneEntry(g.Entries[i])
	}
	out.Groups = cloneGroups(g.Groups)
	return out
}

func cloneEntry(e gokeepasslib.Entry) gokeepasslib.Entry {
	out := e
	// ValueData 含将被 setContent 原地修改的字段，必须复制切片本体。
	out.Values = make([]gokeepasslib.ValueData, len(e.Values))
	copy(out.Values, e.Values)
	return out
}
