package local

import "slices"

// reorder returns all, the order of things of one kind, with id moved to just
// before the one called before, or to the end if that is 0, and whether that
// changes the order of those shown.
//
// all has those in the Trash too, whose places matter once they are restored,
// and shown is all without them. The thing moved passes no more of what is in
// the Trash than it must to change places with what is shown.
func reorder[ID ~int64](all, shown []ID, id, before ID) ([]ID, bool) {
	if id == before {
		return all, false
	}
	isID := func(other ID) bool { return other == id }
	from := slices.Index(shown, id)
	others := slices.DeleteFunc(slices.Clone(shown), isID)
	to := len(others)
	if before != 0 {
		to = slices.Index(others, before)
	}
	if to == from {
		return all, false
	}
	all = slices.DeleteFunc(slices.Clone(all), isID)
	if to > from {
		return slices.Insert(all, slices.Index(all, others[to-1])+1, id), true
	}
	return slices.Insert(all, slices.Index(all, others[to]), id), true
}
