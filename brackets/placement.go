package brackets

// Placements in a double-elimination bracket come in groups of ties: 1st, 2nd,
// 3rd, 4th, 5th, 7th, 9th, 13th, 17th, 25th and so on. After 4th, the groups
// are 2, 2, 4, 4, 8, 8... places wide. Groups are counted from 0.

// PlacementGroup returns the first placement of group g, and how many places
// it covers.
func PlacementGroup(g int) (start, width int) {
	if g < 4 {
		return max(g, 0) + 1, 1
	}
	start, width = 5, 2
	for t := 4; t < g; t++ {
		start += width
		if (t+1)%2 == 0 {
			width *= 2
		}
	}
	return start, width
}

// PlacementTier returns the group a placement, or seed, is in.
func PlacementTier(place int) int {
	g := 0
	for {
		start, width := PlacementGroup(g)
		if place < start+width {
			return g
		}
		g++
	}
}
