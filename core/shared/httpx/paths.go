package httpx

import "strings"

// Under reports whether a path is the section itself or lies below it. "/admin" and "/admin/users" are under
// "/admin"; "/admin-2" is not, because it is a page address that only starts with the same letters.
func Under(path, section string) bool {
	return path == section || strings.HasPrefix(path, section+"/")
}
