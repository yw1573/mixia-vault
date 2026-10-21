package vault

import (
	"encoding/hex"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

// Groups 返回扁平化的分组树（含 KDBX 根分组），按深度优先顺序排列。
func (db *DB) Groups() []Group {
	out := make([]Group, 0, 8)
	var walk func(groups []gokeepasslib.Group, parent string)
	walk = func(groups []gokeepasslib.Group, parent string) {
		for i := range groups {
			g := &groups[i]
			out = append(out, groupView(g, parent))
			walk(g.Groups, formatUUID(g.UUID))
		}
	}
	walk(db.inner.Content.Root.Groups, "")
	return out
}

func groupView(g *gokeepasslib.Group, parentUUID string) Group {
	return Group{
		UUID:       formatUUID(g.UUID),
		Name:       g.Name,
		ParentUUID: parentUUID,
		Notes:      g.Notes,
		IconID:     g.IconID,
		CreatedAt:  timeString(g.Times.CreationTime),
		ModifiedAt: timeString(g.Times.LastModificationTime),
	}
}

func timeString(t *w.TimeWrapper) string {
	if t == nil {
		return ""
	}
	return formatTime(t.Time)
}

func formatUUID(u gokeepasslib.UUID) string { return hex.EncodeToString(u[:]) }

// parseUUID 把 API 的 32 位十六进制字符串解析为 KDBX UUID；
// 格式非法与查无此分组一样返回 ErrNotFound，避免泄漏内部差异。
func parseUUID(s string) (gokeepasslib.UUID, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 16 {
		return gokeepasslib.UUID{}, ErrNotFound
	}
	var u gokeepasslib.UUID
	copy(u[:], b)
	return u, nil
}

func nowPtr() *w.TimeWrapper {
	t := w.Now()
	return &t
}

func findGroup(groups []gokeepasslib.Group, id gokeepasslib.UUID) *gokeepasslib.Group {
	for i := range groups {
		if groups[i].UUID == id {
			return &groups[i]
		}
		if g := findGroup(groups[i].Groups, id); g != nil {
			return g
		}
	}
	return nil
}

// findGroupWithParent 同时返回分组所属父分组的 UUID，供更新响应回填 parentUuid。
func findGroupWithParent(groups []gokeepasslib.Group, id gokeepasslib.UUID, parent string) (*gokeepasslib.Group, string) {
	for i := range groups {
		if groups[i].UUID == id {
			return &groups[i], parent
		}
		if g, p := findGroupWithParent(groups[i].Groups, id, formatUUID(groups[i].UUID)); g != nil {
			return g, p
		}
	}
	return nil, ""
}

func (db *DB) CreateGroup(in GroupInput) (Group, error) {
	g := gokeepasslib.NewGroup()
	g.Name = in.Name
	g.Notes = in.Notes
	g.IconID = in.IconID
	if in.ParentUUID == "" {
		// 快照切片头：append 只写新位置，失败时写回即可撤销。
		prev := db.inner.Content.Root.Groups
		db.inner.Content.Root.Groups = append(prev, g)
		if err := db.Save(); err != nil {
			db.inner.Content.Root.Groups = prev
			return Group{}, err
		}
		return groupView(&g, ""), nil
	}
	id, err := parseUUID(in.ParentUUID)
	if err != nil {
		return Group{}, err
	}
	parent := findGroup(db.inner.Content.Root.Groups, id)
	if parent == nil {
		return Group{}, ErrNotFound
	}
	prev := parent.Groups
	parent.Groups = append(prev, g)
	if err := db.Save(); err != nil {
		parent.Groups = prev
		return Group{}, err
	}
	return groupView(&g, in.ParentUUID), nil
}

func (db *DB) UpdateGroup(uuid string, patch GroupPatch) (Group, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return Group{}, err
	}
	g, parent := findGroupWithParent(db.inner.Content.Root.Groups, id, "")
	if g == nil {
		return Group{}, ErrNotFound
	}
	oldName, oldNotes, oldIconID := g.Name, g.Notes, g.IconID
	oldModified := g.Times.LastModificationTime
	if patch.Name != nil {
		g.Name = *patch.Name
	}
	if patch.Notes != nil {
		g.Notes = *patch.Notes
	}
	if patch.IconID != nil {
		g.IconID = *patch.IconID
	}
	g.Times.LastModificationTime = nowPtr()
	if err := db.Save(); err != nil {
		// 磁盘写失败时内存不得残留已改状态：恢复字段与修改时间。
		g.Name, g.Notes, g.IconID = oldName, oldNotes, oldIconID
		g.Times.LastModificationTime = oldModified
		return Group{}, err
	}
	return groupView(g, parent), nil
}

// isRootGroup 判断目标是否为 KDBX 数据库根分组
// （RootData.Groups[0]，vault.Create 与 KeePass 惯例均把它放在首位）。
func (db *DB) isRootGroup(id gokeepasslib.UUID) bool {
	root := db.inner.Content.Root
	return root != nil && len(root.Groups) > 0 && root.Groups[0].UUID == id
}

// DeleteGroup 删除分组及其全部子分组与条目，返回实际删除的分组数、条目数。
// KDBX 根分组受保护，返回 ErrRootGroup；Save 失败时内存完整恢复。
func (db *DB) DeleteGroup(uuid string) (int, int, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return 0, 0, err
	}
	if db.isRootGroup(id) {
		return 0, 0, ErrRootGroup
	}
	var removedGroups, removedEntries int
	var remove func(groups []gokeepasslib.Group) []gokeepasslib.Group
	remove = func(groups []gokeepasslib.Group) []gokeepasslib.Group {
		// 新建输出切片：原数组只读，快照头写回即可完整回滚。
		out := make([]gokeepasslib.Group, 0, len(groups))
		for _, g := range groups {
			if g.UUID == id {
				countGroup(g, &removedGroups, &removedEntries)
				continue
			}
			g.Groups = remove(g.Groups)
			out = append(out, g)
		}
		return out
	}
	next := remove(db.inner.Content.Root.Groups)
	if removedGroups == 0 {
		return 0, 0, ErrNotFound
	}
	prev := db.inner.Content.Root.Groups
	db.inner.Content.Root.Groups = next
	if err := db.Save(); err != nil {
		db.inner.Content.Root.Groups = prev
		return 0, 0, err
	}
	return removedGroups, removedEntries, nil
}

func countGroup(g gokeepasslib.Group, groups, entries *int) {
	*groups = *groups + 1
	*entries += len(g.Entries)
	for _, sub := range g.Groups {
		countGroup(sub, groups, entries)
	}
}
