package vault

import "github.com/tobischo/gokeepasslib/v3"

// checkCompatible 拒绝当前后端不支持的数据库内容（附件）。
func checkCompatible(db *gokeepasslib.Database) error {
	if db.Content.Root == nil {
		return nil
	}
	bad := false
	var walk func(groups []gokeepasslib.Group)
	walk = func(groups []gokeepasslib.Group) {
		for _, g := range groups {
			for _, e := range g.Entries {
				if len(e.Binaries) > 0 {
					bad = true
				}
			}
			walk(g.Groups)
		}
	}
	walk(db.Content.Root.Groups)
	if bad {
		return ErrUnsupportedContent
	}
	return nil
}
