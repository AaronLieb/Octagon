package played

import "math"

// sureRatio is how many times likelier one way round must be to be sure.
const sureRatio = 10

// Sides says which way round two players are from the characters on screen,
// left then right (0 if unknown): swapped means the second player is on the
// left. sure is false for a ditto or characters neither has played.
func Sides(first, second Odds, left, right int) (swapped, sure bool) {
	chance := func(o Odds, c int) float64 {
		if c == 0 {
			return 1
		}
		return o.Chance(c)
	}
	straight := chance(first, left) * chance(second, right)
	crossed := chance(second, left) * chance(first, right)
	if left == right || straight == crossed {
		return false, false
	}
	ratio := math.Max(straight, crossed) / math.Min(straight, crossed)
	return crossed > straight, ratio >= sureRatio
}
