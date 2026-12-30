package conflicts

import (
	"math/rand/v2"
	"runtime"
	"sync"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/charmbracelet/log"
)

const (
	ConflictResolutionAttempts = 5000
	ConflictResolutionVariance = 8
	AttemptsAddedPerRound      = 5000
	MinVariance                = 3
	MaxAttemptsPerRound        = 30000
)

type monteCarloResult struct {
	players []brackets.Player
	score   float64
}

// ResolveConflicts reorders players to minimize the conflict score, keeping seeds 1 and 2.
func ResolveConflicts(bracket *brackets.Bracket, conflicts []Conflict, players []brackets.Player) []brackets.Player {
	relevant := ForPlayers(conflicts, players)
	log.Debug("conflicts between entrants", "relevant", len(relevant), "skipped", len(conflicts)-len(relevant))
	conflicts = relevant
	cache := newConflictCache(players, bracket)

	best := players
	lowestScore := calculateConflictScoreCached(cache, conflicts, players)

	log.Infof("conflictScore before resolution: %.2f", lowestScore)
	printUnresolved(bracket, conflicts, players)

	if lowestScore > 0.0 {
		best, lowestScore = runParallelMonteCarlo(cache, conflicts, players, lowestScore)
	}

	logResults(players, best, bracket, conflicts, lowestScore)
	return best
}

func runParallelMonteCarlo(cache *conflictCache, conflicts []Conflict, players []brackets.Player, initialScore float64) ([]brackets.Player, float64) {
	best := players
	lowestScore := initialScore
	numWorkers := runtime.NumCPU()

	for v := ConflictResolutionVariance; v > MinVariance && lowestScore > 0.0; v-- {
		attempts := calculateAttempts(v)
		log.Debug("Running parallel monte carlo", "variance", v, "attempts", attempts, "workers", numWorkers)

		result := runVarianceIteration(cache, conflicts, players, best, v, attempts, numWorkers, lowestScore)
		if result.score < lowestScore {
			log.Debug("Found new best", "variance", v, "score", result.score)
			lowestScore = result.score
			best = result.players

			if result.score == 0.0 {
				log.Info("Perfect solution found, terminating early")
				break
			}
		}
	}

	return best, lowestScore
}

// restartInterval is how many attempts without improvement a worker takes before
// walking from the original seeding again, to escape local minima.
const restartInterval = 200

// runVarianceIteration hill-climbs from startBest in parallel: resolving several
// set requests at once needs several seed moves to build on each other.
func runVarianceIteration(cache *conflictCache, conflicts []Conflict, original, startBest []brackets.Player, variance, attempts, numWorkers int, currentBest float64) monteCarloResult {
	resultChan := make(chan monteCarloResult, numWorkers)
	attemptsPerWorker := attempts / numWorkers

	var wg sync.WaitGroup
	for range numWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()

			workerBest := make([]brackets.Player, len(startBest))
			copy(workerBest, startBest)
			workerLowest := currentBest

			walkFrom := workerBest
			sinceImprovement := 0

			for i := range attemptsPerWorker {
				if i > 0 && sinceImprovement >= restartInterval {
					walkFrom = original
					sinceImprovement = 0
				}

				newPlayers := randomizeSeeds(walkFrom, variance)
				score := calculateConflictScoreCached(cache, conflicts, newPlayers)

				if score < workerLowest {
					workerLowest = score
					workerBest = make([]brackets.Player, len(newPlayers))
					copy(workerBest, newPlayers)
					walkFrom = workerBest
					sinceImprovement = 0
				} else {
					sinceImprovement++
				}
			}

			resultChan <- monteCarloResult{workerBest, workerLowest}
		}()
	}

	go func() {
		wg.Wait()
		close(resultChan)
	}()

	bestResult := monteCarloResult{startBest, currentBest}
	for result := range resultChan {
		if result.score < bestResult.score {
			bestResult = result
		}
	}

	return bestResult
}

// randomizeSeeds perturbs the seeding, keeping seeds 1 and 2: adjacent swaps
// fine-tune it, and an occasional long-range swap moves a player further than
// adjacent swaps would in any reasonable number of attempts.
func randomizeSeeds(players []brackets.Player, variance int) []brackets.Player {
	newPlayers := make([]brackets.Player, len(players))
	copy(newPlayers, players)

	if len(players) < 4 {
		return newPlayers
	}

	if rand.IntN(variance) == 0 {
		shufStart := 2
		n := len(players) - shufStart
		i := shufStart + rand.IntN(n)
		j := shufStart + rand.IntN(n)
		if i != j {
			newPlayers[i], newPlayers[j] = newPlayers[j], newPlayers[i]
		}
	}

	for k := range players[3:] {
		i := k + 3
		if rand.IntN(variance) == 0 {
			newPlayers[i], newPlayers[i-1] = newPlayers[i-1], newPlayers[i]
		}
	}

	return newPlayers
}

func calculateAttempts(variance int) int {
	extraRounds := ConflictResolutionVariance - variance
	return min(int(ConflictResolutionAttempts+AttemptsAddedPerRound*extraRounds), MaxAttemptsPerRound)
}

func logResults(original, final []brackets.Player, bracket *brackets.Bracket, conflicts []Conflict, score float64) {
	log.Info("Seeds after conflict resolution", "score", score)
	printSeeds(original, final)

	_, numConflicts := checkConflict(bracket, conflicts, final)
	if numConflicts > 0 {
		log.Warnf("%d conflicts were unresolved", numConflicts)
		printUnresolved(bracket, conflicts, final)
	}

	log.Debug("Finished conflict resolution", "score", score)
}
