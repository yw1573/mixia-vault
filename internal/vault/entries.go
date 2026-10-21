package vault

import (
	"strings"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

func setContent(e *gokeepasslib.Entry, key, value string, protected bool) {
	if v := e.Get(key); v != nil {
		v.Value.Content = value
		v.Value.Protected = w.NewBoolWrapper(protected)
		return
	}
	e.Values = append(e.Values, gokeepasslib.ValueData{
		Key:   key,
		Value: gokeepasslib.V{Content: value, Protected: w.NewBoolWrapper(protected)},
	})
}

func summaryFrom(e gokeepasslib.Entry, groupUUID string) EntrySummary {
	return EntrySummary{
		UUID:         formatUUID(e.UUID),
		Title:        e.GetContent("Title"),
		Username:     e.GetContent("UserName"),
		URL:          e.GetContent("URL"),
		GroupUUID:    groupUUID,
		CreatedAt:    timeString(e.Times.CreationTime),
		ModifiedAt:   timeString(e.Times.LastModificationTime),
		LastAccessed: timeString(e.Times.LastAccessTime),
	}
}

func walkEntries(groups []gokeepasslib.Group, fn func(*gokeepasslib.Group, *gokeepasslib.Entry)) {
	for i := range groups {
		g := &groups[i]
		for j := range g.Entries {
			fn(g, &g.Entries[j])
		}
		walkEntries(g.Groups, fn)
	}
}

// ListEntries 按文本（title/username/url，不区分大小写）与分组过滤全部条目，
// 返回分页切片与过滤后总数。摘要不含密码与备注。
func (db *DB) ListEntries(q Query) ([]EntrySummary, int) {
	text := strings.ToLower(q.Text)
	var all []EntrySummary
	walkEntries(db.inner.Content.Root.Groups, func(g *gokeepasslib.Group, e *gokeepasslib.Entry) {
		s := summaryFrom(*e, formatUUID(g.UUID))
		if text != "" {
			hay := strings.ToLower(s.Title + "\n" + s.Username + "\n" + s.URL)
			if !strings.Contains(hay, text) {
				return
			}
		}
		if q.GroupUUID != "" && s.GroupUUID != q.GroupUUID {
			return
		}
		all = append(all, s)
	})
	total := len(all)
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 100
	}
	start := (q.Page - 1) * q.PageSize
	if start < 0 || start >= total {
		return []EntrySummary{}, total
	}
	end := start + q.PageSize
	if end > total {
		end = total
	}
	return all[start:end], total
}

func (db *DB) findEntry(uuid string) (*gokeepasslib.Group, *gokeepasslib.Entry, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return nil, nil, ErrNotFound
	}
	var foundGroup *gokeepasslib.Group
	var foundEntry *gokeepasslib.Entry
	walkEntries(db.inner.Content.Root.Groups, func(g *gokeepasslib.Group, e *gokeepasslib.Entry) {
		if foundEntry == nil && e.UUID == id {
			foundGroup, foundEntry = g, e
		}
	})
	if foundEntry == nil {
		return nil, nil, ErrNotFound
	}
	return foundGroup, foundEntry, nil
}

// GetEntry 返回条目详情（含密码与备注）。
func (db *DB) GetEntry(uuid string) (EntryDetail, error) {
	g, e, err := db.findEntry(uuid)
	if err != nil {
		return EntryDetail{}, err
	}
	d := EntryDetail{EntrySummary: summaryFrom(*e, formatUUID(g.UUID))}
	d.Password = e.GetPassword()
	d.Notes = e.GetContent("Notes")
	return d, nil
}

// CreateEntry 在指定分组创建条目；密码与备注以 protected 字段写入。
// Save 失败时移除新节点，内存不留痕。
func (db *DB) CreateEntry(in EntryInput) (EntryDetail, error) {
	id, err := parseUUID(in.GroupUUID)
	if err != nil {
		return EntryDetail{}, ErrNotFound
	}
	g := findGroup(db.inner.Content.Root.Groups, id)
	if g == nil {
		return EntryDetail{}, ErrNotFound
	}
	e := gokeepasslib.NewEntry()
	setContent(&e, "Title", in.Title, false)
	setContent(&e, "UserName", in.Username, false)
	setContent(&e, "URL", in.URL, false)
	setContent(&e, "Password", in.Password, true)
	setContent(&e, "Notes", in.Notes, true)
	// 快照切片头：append 只写新位置，失败时写回即可撤销。
	prev := g.Entries
	g.Entries = append(prev, e)
	if err := db.Save(); err != nil {
		g.Entries = prev
		return EntryDetail{}, err
	}
	d := EntryDetail{EntrySummary: summaryFrom(e, in.GroupUUID)}
	d.Password, d.Notes = in.Password, in.Notes
	return d, nil
}

// UpdateEntry 按补丁更新条目字段，支持通过 GroupUUID 迁移到其他分组。
// Save 失败时字段、分组归属与时间全部回滚。
func (db *DB) UpdateEntry(uuid string, p EntryPatch) (EntryDetail, error) {
	g, e, err := db.findEntry(uuid)
	if err != nil {
		return EntryDetail{}, err
	}
	// 先校验迁移目标，避免字段改完才发现分组不存在。
	var dst *gokeepasslib.Group
	if p.GroupUUID != nil && *p.GroupUUID != formatUUID(g.UUID) {
		newID, err := parseUUID(*p.GroupUUID)
		if err != nil {
			return EntryDetail{}, ErrNotFound
		}
		dst = findGroup(db.inner.Content.Root.Groups, newID)
		if dst == nil {
			return EntryDetail{}, ErrNotFound
		}
	}
	// 快照字段与时间（值复制）：setContent 原地改已存在的值，快照副本不受影响。
	// orig 锚定源分组中的原对象，迁移后 e 指向新副本，回滚必须改回 orig。
	orig := e
	oldValues := append([]gokeepasslib.ValueData(nil), e.Values...)
	oldTimes := e.Times
	src := g
	prevSrc := src.Entries
	var prevDst []gokeepasslib.Entry
	if p.Title != nil {
		setContent(e, "Title", *p.Title, false)
	}
	if p.Username != nil {
		setContent(e, "UserName", *p.Username, false)
	}
	if p.URL != nil {
		setContent(e, "URL", *p.URL, false)
	}
	if p.Password != nil {
		setContent(e, "Password", *p.Password, true)
	}
	if p.Notes != nil {
		setContent(e, "Notes", *p.Notes, true)
	}
	if dst != nil {
		moved := *e
		// 新建切片移除：原数组只读，快照头写回即可回滚归属。
		out := make([]gokeepasslib.Entry, 0, len(src.Entries)-1)
		for i := range src.Entries {
			if src.Entries[i].UUID != e.UUID {
				out = append(out, src.Entries[i])
			}
		}
		src.Entries = out
		prevDst = dst.Entries
		dst.Entries = append(dst.Entries, moved)
		e = &dst.Entries[len(dst.Entries)-1]
	}
	e.Times.LastModificationTime = nowPtr()
	if err := db.Save(); err != nil {
		orig.Values = oldValues
		orig.Times = oldTimes
		if dst != nil {
			src.Entries = prevSrc
			dst.Entries = prevDst
		}
		return EntryDetail{}, err
	}
	return db.GetEntry(formatUUID(e.UUID))
}

// DeleteEntry 删除条目；Save 失败时内存完整恢复。
func (db *DB) DeleteEntry(uuid string) error {
	id, err := parseUUID(uuid)
	if err != nil {
		return ErrNotFound
	}
	var found bool
	var remove func(groups []gokeepasslib.Group) []gokeepasslib.Group
	remove = func(groups []gokeepasslib.Group) []gokeepasslib.Group {
		// 新建输出切片：原数组只读，快照头写回即可完整回滚。
		out := make([]gokeepasslib.Group, 0, len(groups))
		for _, g := range groups {
			if len(g.Entries) > 0 {
				entries := make([]gokeepasslib.Entry, 0, len(g.Entries))
				for _, e := range g.Entries {
					if e.UUID == id {
						found = true
						continue
					}
					entries = append(entries, e)
				}
				g.Entries = entries
			}
			g.Groups = remove(g.Groups)
			out = append(out, g)
		}
		return out
	}
	next := remove(db.inner.Content.Root.Groups)
	if !found {
		return ErrNotFound
	}
	prev := db.inner.Content.Root.Groups
	db.inner.Content.Root.Groups = next
	if err := db.Save(); err != nil {
		db.inner.Content.Root.Groups = prev
		return err
	}
	return nil
}
