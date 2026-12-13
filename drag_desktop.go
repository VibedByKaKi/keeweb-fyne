//go:build !android && !ios

package main

import "fyne.io/fyne/v2"

// A phone scrolls a list with a drag, so only a desktop and a browser let a row be dragged.

func (r *entryRow) Dragged(e *fyne.DragEvent) {
	if r.entry != nil && r.app != nil {
		r.app.dragging(r.entry, nil, titleOf(r.entry), e)
	}
}

func (r *entryRow) DragEnd() {
	if r.app != nil {
		r.app.dropAt()
	}
}

func (r *tapRow) Dragged(e *fyne.DragEvent) {
	if r.OnDrag != nil {
		r.OnDrag(e)
	}
}

func (r *tapRow) DragEnd() {
	if r.OnDragEnd != nil {
		r.OnDragEnd()
	}
}
