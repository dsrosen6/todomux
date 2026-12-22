package todo

import (
	"context"
	"fmt"
)

// What a first start makes, whichever client it is in: see
// [CreateFirstCanvas].
const (
	// FirstCanvas names the canvas created when there is none.
	FirstCanvas = "Main"
	// FirstCollection names the collection created on a fresh database,
	// and the view of it.
	FirstCollection = "Inbox"
)

// CreateFirstCanvas creates Main: the canvas there is when there is no
// other. On a fresh database, with no collections either, it also creates
// the Inbox collection and a Checklist view of it (see [CreateInbox]), and
// Main shows that view, so the user can start adding tasks at once.
// Otherwise Main holds one empty widget.
func CreateFirstCanvas(ctx context.Context, svc Service) (Canvas, error) {
	root := WidgetNode{}
	collections, err := svc.ListCollections(ctx)
	if err != nil {
		return Canvas{}, fmt.Errorf("loading collections: %w", err)
	}
	if len(collections) == 0 {
		v, err := CreateInbox(ctx, svc)
		if err != nil {
			return Canvas{}, err
		}
		root.ViewID = v.ID
	}
	c, err := svc.SaveCanvas(ctx, Canvas{Name: FirstCanvas, Root: root})
	if err != nil {
		return Canvas{}, fmt.Errorf("creating canvas %s: %w", FirstCanvas, err)
	}
	return c, nil
}

// CreateInbox creates the Inbox collection and a same-named Checklist view
// showing it, which it returns.
func CreateInbox(ctx context.Context, svc Service) (View, error) {
	c, err := svc.CreateCollection(ctx, FirstCollection)
	if err != nil {
		return View{}, fmt.Errorf("creating collection %s: %w", FirstCollection, err)
	}
	v, err := svc.SaveView(ctx, View{Name: c.Name, Type: ViewChecklist, Collection: c.ID})
	if err != nil {
		return View{}, fmt.Errorf("creating view %s: %w", c.Name, err)
	}
	return v, nil
}
