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
		db.inner.Content.Root.Groups = append(db.inner.Content.Root.Groups, g)
	} else {
		id, err := parseUUID(in.ParentUUID)
		if err != nil {
			return Group{}, err
		}
		parent := findGroup(db.inner.Content.Root.Groups, id)
		if parent == nil {
			return Group{}, ErrNotFound
		}
		parent.Groups = append(parent.Groups, g)
	}
	if err := db.Save(); err != nil {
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
		return Group{}, err
	}
	return groupView(g, parent), nil
}

// DeleteGroup 删除分组及其全部子分组与条目，返回实际删除的分组数、条目数。
func (db *DB) DeleteGroup(uuid string) (int, int, error) {
	id, err := parseUUID(uuid)
	if err != nil {
		return 0, 0, err
	}
	var removedGroups, removedEntries int
	var remove func(groups []gokeepasslib.Group) []gokeepasslib.Group
	remove = func(groups []gokeepasslib.Group) []gokeepasslib.Group {
		out := groups[:0]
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
	db.inner.Content.Root.Groups = remove(db.inner.Content.Root.Groups)
	if removedGroups == 0 {
		return 0, 0, ErrNotFound
	}
	if err := db.Save(); err != nil {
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
