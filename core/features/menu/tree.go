// Package menu is the Menu feature: the header and footer menus, their entries (links to published pages or to
// addresses, nested up to three levels), the editor in the admin and the menus that visitors see.
// Files: tree.go (the rules for order and nesting, no I/O), store.go (rows), admin.go (the editor's routes),
// view.go (what the editor shows), public.go (what visitors see).
package menu

import "sort"

// MaxDepth is how many levels a menu may have: the top level and two levels below it.
const MaxDepth = 3

// MaxItems is how many entries one menu may hold.
const MaxItems = 60

// Item is one entry of a menu as stored. Parent 0 means the top level. PageID 0 means the entry links to URL.
type Item struct {
	ID     int64
	Parent int64
	Sort   int
	Label  string
	PageID int64
	URL    string
	Slug   string // address of the linked page, when PageID is set
	Status string // status of the linked page, when PageID is set
}

// placement is where one entry goes: its parent, and its place among the parent's entries, counted from 1.
type placement struct {
	ID, Parent int64
	Sort       int
}

// tree is one menu: its entries by id, and the ids of each parent's entries in display order.
type tree struct {
	byID map[int64]Item
	kids map[int64][]int64
}

// newTree groups the entries by parent, in the order they are stored (sort, then id).
func newTree(items []Item) *tree {
	t := &tree{byID: map[int64]Item{}, kids: map[int64][]int64{}}
	sorted := append([]Item(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Sort != sorted[j].Sort {
			return sorted[i].Sort < sorted[j].Sort
		}
		return sorted[i].ID < sorted[j].ID
	})
	for _, it := range sorted {
		t.byID[it.ID] = it
		t.kids[it.Parent] = append(t.kids[it.Parent], it.ID)
	}
	return t
}

// depth is the level of an entry: 1 for the top level, 0 when there is no such entry.
func (t *tree) depth(id int64) int {
	d := 0
	for id != 0 && d <= len(t.byID) {
		d++
		id = t.byID[id].Parent
	}
	return d
}

// height is how many levels lie below an entry: 0 for an entry without children.
func (t *tree) height(id int64) int {
	h := 0
	for _, c := range t.kids[id] {
		h = max(h, t.height(c)+1)
	}
	return h
}

// siblings returns the entries that share an entry's parent, and the entry's index among them (-1 if unknown).
func (t *tree) siblings(id int64) ([]int64, int) {
	list := t.kids[t.byID[id].Parent]
	for i, x := range list {
		if x == id {
			return list, i
		}
	}
	return nil, -1
}

// move swaps an entry with its neighbour above (dir -1) or below (dir 1). It reports whether anything moved.
func (t *tree) move(id int64, dir int) bool {
	list, i := t.siblings(id)
	j := i + dir
	if i < 0 || j < 0 || j >= len(list) {
		return false
	}
	list[i], list[j] = list[j], list[i]
	return true
}

// indent makes an entry the last child of the entry above it. It returns the message key of the mistake, or "".
func (t *tree) indent(id int64) string {
	list, i := t.siblings(id)
	if i <= 0 {
		return "menu.error.indent"
	}
	above := list[i-1]
	if t.depth(above)+1+t.height(id) > MaxDepth {
		return "menu.error.depth"
	}
	t.detach(id)
	t.kids[above] = append(t.kids[above], id)
	t.setParent(id, above)
	return ""
}

// outdent moves an entry out of its parent, to the place right after the parent. The top level stays as it is.
func (t *tree) outdent(id int64) {
	p := t.byID[id].Parent
	if p == 0 {
		return
	}
	g := t.byID[p].Parent
	t.detach(id)
	list := t.kids[g]
	at := 0
	for i, x := range list {
		if x == p {
			at = i + 1
		}
	}
	list = append(list, 0)
	copy(list[at+1:], list[at:])
	list[at] = id
	t.kids[g] = list
	t.setParent(id, g)
}

// remove deletes an entry and everything below it, and returns the ids that were removed.
func (t *tree) remove(id int64) []int64 {
	t.detach(id)
	var gone []int64
	var walk func(int64)
	walk = func(x int64) {
		gone = append(gone, x)
		for _, c := range t.kids[x] {
			walk(c)
		}
		delete(t.kids, x)
		delete(t.byID, x)
	}
	walk(id)
	return gone
}

// detach takes an entry out of its parent's list. The entry itself stays known.
func (t *tree) detach(id int64) {
	p := t.byID[id].Parent
	list := t.kids[p]
	for i, x := range list {
		if x == id {
			t.kids[p] = append(list[:i:i], list[i+1:]...)
			return
		}
	}
}

func (t *tree) setParent(id, parent int64) {
	it := t.byID[id]
	it.Parent = parent
	t.byID[id] = it
}

// placements lists every entry in display order, each with its parent and place. An entry comes before its children.
func (t *tree) placements() []placement {
	var out []placement
	var walk func(int64)
	walk = func(parent int64) {
		for i, id := range t.kids[parent] {
			out = append(out, placement{ID: id, Parent: parent, Sort: i + 1})
			walk(id)
		}
	}
	walk(0)
	return out
}

// rearrange replaces the arrangement with the one the editor sent: every entry once, in display order, each with its
// parent. A child must come after its parent, and no entry may go below MaxDepth. It returns the message key of the
// mistake, or "" when the arrangement is accepted.
func (t *tree) rearrange(list []placement) string {
	if len(list) != len(t.byID) {
		return "menu.error.order"
	}
	depth := map[int64]int{0: 0}
	kids := map[int64][]int64{}
	seen := map[int64]bool{}
	for _, p := range list {
		d, known := depth[p.Parent]
		if _, ok := t.byID[p.ID]; !ok || seen[p.ID] || !known {
			return "menu.error.order"
		}
		if d+1 > MaxDepth {
			return "menu.error.depth"
		}
		seen[p.ID] = true
		depth[p.ID] = d + 1
		kids[p.Parent] = append(kids[p.Parent], p.ID)
	}
	for _, p := range list {
		t.setParent(p.ID, p.Parent)
	}
	t.kids = kids
	return ""
}
