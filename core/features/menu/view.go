package menu

import "strings"

// section is one menu on the editor page: its heading, its entries and the choices for a new entry.
type section struct {
	Position      string
	Heading       string
	Root          adminList
	ParentOptions []parentOption
}

// adminList is one level of the editor's tree. L is the language; the nested template reads it from here.
type adminList struct {
	L        string
	Position string
	Parent   int64
	Items    []adminNode
}

// adminNode is one entry in the editor, with the buttons that apply to it.
type adminNode struct {
	ID                                    int64
	PageID                                int64
	Label, URL, Slug, Status              string
	CanUp, CanDown, CanIndent, CanOutdent bool
	HasSub                                bool
	Sub                                   adminList
}

// parentOption is an entry that a new entry may be placed under. Label starts with dashes that show its level.
type parentOption struct {
	ID    int64
	Label string
}

// adminTree builds the editor's view of the entries under parent, one level at a time.
func adminTree(t *tree, position, lang string, parent int64) adminList {
	list := adminList{L: lang, Position: position, Parent: parent}
	ids := t.kids[parent]
	for i, id := range ids {
		it := t.byID[id]
		n := adminNode{ID: id, PageID: it.PageID, Label: it.Label, URL: it.URL, Slug: it.Slug, Status: it.Status,
			CanUp: i > 0, CanDown: i < len(ids)-1, CanOutdent: parent != 0,
			CanIndent: i > 0 && t.depth(ids[i-1])+1+t.height(id) <= MaxDepth}
		if len(t.kids[id]) > 0 {
			n.HasSub = true
			n.Sub = adminTree(t, position, lang, id)
		}
		list.Items = append(list.Items, n)
	}
	return list
}

// parentOptions lists the entries that a new entry may go under, shown with dashes for their level.
func parentOptions(t *tree, parent int64, level int, out []parentOption) []parentOption {
	for _, id := range t.kids[parent] {
		if t.depth(id) < MaxDepth {
			out = append(out, parentOption{ID: id, Label: strings.Repeat("— ", level) + t.byID[id].Label})
		}
		out = parentOptions(t, id, level+1, out)
	}
	return out
}
