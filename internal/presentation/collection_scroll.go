package presentation

// CollectionSpan is a capsule's measured horizontal interval. All spans use
// the same coordinate space and follow the visible collection order.
type CollectionSpan struct {
	Start float64
	End   float64
}

// CollectionRevealSpan includes one neighbor on either side so a collection
// change reveals where navigation can continue in both directions. Narrow
// viewports share the remaining width between the neighbors, keeping the
// selection complete. The platform scroll view applies the smallest movement.
func CollectionRevealSpan(items []CollectionSpan, selected int, viewportWidth float64) (CollectionSpan, bool) {
	if selected < 0 || selected >= len(items) || viewportWidth <= 0 {
		return CollectionSpan{}, false
	}
	selection := items[selected]
	if selection.End-selection.Start >= viewportWidth {
		return selection, true
	}
	span := CollectionSpan{
		Start: items[max(0, selected-1)].Start,
		End:   items[min(selected+1, len(items)-1)].End,
	}
	if span.End-span.Start > viewportWidth {
		spare := viewportWidth - (selection.End - selection.Start)
		start := max(span.Start, selection.Start-spare/2)
		span.End = min(span.End, start+viewportWidth)
		span.Start = max(span.Start, span.End-viewportWidth)
	}
	return span, true
}
