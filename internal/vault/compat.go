package vault

import "github.com/tobischo/gokeepasslib/v3"

// checkCompatible 拒绝当前后端不支持的数据库内容（附件）。
// 附件可能出现在条目本体、历史条目或二进制池中，任一非空均拒绝。
func checkCompatible(db *gokeepasslib.Database) error {
	if db.Content.InnerHeader != nil && len(db.Content.InnerHeader.Binaries) > 0 {
		return ErrUnsupportedContent
	}
	if db.Content.Meta != nil && len(db.Content.Meta.Binaries) > 0 {
		return ErrUnsupportedContent
	}
	if db.Content.Root == nil {
		return nil
	}
	if groupsHaveBinaries(db.Content.Root.Groups) {
		return ErrUnsupportedContent
	}
	return nil
}

func groupsHaveBinaries(groups []gokeepasslib.Group) bool {
	for _, g := range groups {
		for _, e := range g.Entries {
			if entryHasBinaries(e) {
				return true
			}
		}
		if groupsHaveBinaries(g.Groups) {
			return true
		}
	}
	return false
}

func entryHasBinaries(e gokeepasslib.Entry) bool {
	if len(e.Binaries) > 0 {
		return true
	}
	for _, h := range e.Histories {
		for _, old := range h.Entries {
			if entryHasBinaries(old) {
				return true
			}
		}
	}
	return false
}
