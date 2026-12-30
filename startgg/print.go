package startgg

import "fmt"

// PrintPlayerCSV prints "ID\tGamerTag".
func PrintPlayerCSV(id any, gamerTag string) {
	fmt.Printf("%s\t%s\n", ToString(id), gamerTag)
}

// PrintPlayerTable prints a player's table row.
func PrintPlayerTable(gamerTag string, id any, firstName, lastName string) {
	fmt.Printf("%-25s %-8s %-15s %-15s\n", gamerTag, ToString(id), firstName, lastName)
}

// PrintPlayerSimple prints "GamerTag ID".
func PrintPlayerSimple(gamerTag string, id any) {
	fmt.Printf("%-30s %s\n", gamerTag, ToString(id))
}

// PrintSeed prints "GamerTag\tSeedNum".
func PrintSeed(gamerTag string, seedNum int) {
	fmt.Printf("%s\t%d.\n", gamerTag, seedNum)
}
