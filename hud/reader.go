package hud

import (
	"embed"
	"fmt"
	"image"
)

//go:embed models/percent.json models/stocks.json models/names.json
var models embed.FS

// blank is a digit head's class for no digit, as in tools/hud/model.py.
const blank = 10

// Side is what the HUD shows of one player.
type Side struct {
	// Percent is the whole number of the damage percent, or -1 when none is
	// shown (between games, or while the player is off screen after a KO).
	Percent int
	// Stocks is the number of stock icons, or -1 when none are shown.
	Stocks int
	// PercentSure and StocksSure are how sure the reader is, 0..1: the
	// least sure of the network's answers that went into each.
	PercentSure, StocksSure float64
	// Name is the fighter's name as the VS screen before a game shows it,
	// such as CAPTAIN FALCON, or "" when it isn't up. NameSure is how sure
	// the reader is of every letter.
	Name     string
	NameSure float64
}

// Reading is the HUD of one frame: the left player, then the right.
type Reading [2]Side

// Reader reads the HUD. It is safe for use by one goroutine at a time.
type Reader struct {
	percent, stocks *net
	names           *lineNet
}

// NewReader loads the embedded models.
func NewReader() (*Reader, error) {
	load := func(name string) (*net, error) {
		data, err := models.ReadFile("models/" + name + ".json")
		if err != nil {
			return nil, fmt.Errorf("read %s model: %w", name, err)
		}
		return loadNet(data)
	}
	percent, err := load("percent")
	if err != nil {
		return nil, err
	}
	stocks, err := load("stocks")
	if err != nil {
		return nil, err
	}
	data, err := models.ReadFile("models/names.json")
	if err != nil {
		return nil, fmt.Errorf("read names model: %w", err)
	}
	names, err := loadLineNet(data)
	if err != nil {
		return nil, err
	}
	return &Reader{percent: percent, stocks: stocks, names: names}, nil
}

// Read reads both players' percent, stocks and name from a frame of the game feed,
// of any size with Ultimate's 16:9 picture filling it.
func (r *Reader) Read(img image.Image) Reading {
	var out Reading
	for p := range out {
		x := input(img, box(percentBox, p, img.Bounds()), r.percent.Width, r.percent.Height)
		out[p].Percent, out[p].PercentSure = percentOf(r.percent.forward(x))
		x = input(img, box(stocksBox, p, img.Bounds()), r.stocks.Width, r.stocks.Height)
		out[p].Stocks, out[p].StocksSure = stocksOf(r.stocks.forward(x))
		out[p].Name, out[p].NameSure = r.name(img, p)
	}
	return out
}

// percentOf decodes the percent heads: shown, hundreds, tens, ones.
func percentOf(heads [][]float32) (int, float64) {
	shown, sure := argmax(heads[0])
	if shown == 0 {
		return -1, sure
	}
	n := 0
	for _, head := range heads[1:] {
		d, s := argmax(head)
		sure = min(sure, s)
		if d == blank {
			d = 0
		}
		n = n*10 + d
	}
	return n, sure
}

// stocksOf decodes the stock heads: shown, then how many.
func stocksOf(heads [][]float32) (int, float64) {
	shown, sure := argmax(heads[0])
	if shown == 0 {
		return -1, sure
	}
	n, s := argmax(heads[1])
	return n, min(sure, s)
}
