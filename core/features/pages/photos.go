package pages

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/vanicms/vanicms/core/features/blocks"
	"github.com/vanicms/vanicms/core/features/media"
)

// listLimit is how many photos the editor offers in its picker.
const listLimit = 200

// library gives the blocks the photos of the media library.
type library struct {
	ctx context.Context
	db  *sql.DB
}

// Photo returns one photo, sized the way a block shows it.
func (l library) Photo(id int64) (blocks.Photo, bool) {
	it, ok := media.Find(l.ctx, l.db, id)
	if !ok {
		return blocks.Photo{}, false
	}
	return photo(it), true
}

// List returns the newest photos for the editor's picker.
func (l library) List() []blocks.Photo {
	items, _ := media.List(l.ctx, l.db, listLimit)
	out := make([]blocks.Photo, 0, len(items))
	for _, it := range items {
		out = append(out, photo(it))
	}
	return out
}

// photo shows the 800 px copy when the library made one, since that is the size pages use.
func photo(it media.Item) blocks.Photo {
	p := blocks.Photo{ID: it.ID, URL: it.URL, Thumb: it.Thumb, Width: it.Width, Height: it.Height,
		Name: fmt.Sprintf("#%d %dx%d", it.ID, it.Width, it.Height)}
	p.WebP = it.WebP
	if it.Medium != "" {
		p.URL, p.Width, p.Height = it.Medium, it.MediumWidth, it.MediumHeight
		p.WebP = it.MediumWebP
	}
	return p
}
