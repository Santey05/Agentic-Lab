// PDF extraction experiment, not a production bank-statement parser.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/ledongthuc/pdf"
)

type token struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"width"`
	Text string  `json:"text"`
}

type row struct {
	Y      float64 `json:"y"`
	Tokens []token `json:"tokens"`
}

type page struct {
	Number int   `json:"number"`
	Rows   []row `json:"rows"`
}

func extract(path string) (pages []page, err error) {
	defer func() {
		if recover() != nil {
			pages = nil
			err = fmt.Errorf("PDF reader panicked; extraction failed")
		}
	}()
	f, reader, err := pdf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open PDF")
	}
	defer f.Close()
	for n := 1; n <= reader.NumPage(); n++ {
		rows, readErr := reader.Page(n).GetTextByRow()
		if readErr != nil {
			return nil, fmt.Errorf("cannot extract page %d", n)
		}
		result := page{Number: n, Rows: []row{}}
		for _, source := range rows {
			line := row{Y: float64(source.Position), Tokens: []token{}}
			for _, word := range source.Content {
				line.Tokens = append(line.Tokens, token{X: word.X, Y: word.Y, W: word.W, Text: word.S})
			}
			sort.SliceStable(line.Tokens, func(i, j int) bool { return line.Tokens[i].X < line.Tokens[j].X })
			result.Rows = append(result.Rows, line)
		}
		sort.SliceStable(result.Rows, func(i, j int) bool { return result.Rows[i].Y > result.Rows[j].Y })
		pages = append(pages, result)
	}
	return pages, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go-pdf-spike <local.pdf>; stdout contains private extracted text")
		os.Exit(2)
	}
	pages, err := extract(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(pages); err != nil {
		fmt.Fprintln(os.Stderr, "cannot write extraction")
		os.Exit(1)
	}
}
