package cli

import (
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
)

type tableOptions struct {
	Title      string
	Headers    []string
	Rows       [][]string
	RightAlign []int // 1-based column numbers
	Borderless bool  // no box borders; use when cells may contain ambiguous-width glyphs
}

func (a *App) printTable(opts tableOptions) {
	if len(opts.Rows) == 0 {
		return
	}
	w := table.NewWriter()
	w.SetOutputMirror(a.Out)
	if opts.Title != "" {
		w.SetTitle(opts.Title)
	}
	header := make(table.Row, len(opts.Headers))
	for i, h := range opts.Headers {
		header[i] = h
	}
	w.AppendHeader(header)
	for _, row := range opts.Rows {
		r := make(table.Row, len(row))
		for i, cell := range row {
			r[i] = cell
		}
		w.AppendRow(r)
	}
	if len(opts.RightAlign) > 0 {
		configs := make([]table.ColumnConfig, 0, len(opts.RightAlign))
		for _, col := range opts.RightAlign {
			configs = append(configs, table.ColumnConfig{Number: col, Align: text.AlignRight})
		}
		w.SetColumnConfigs(configs)
	}
	w.SetStyle(table.StyleLight)
	if opts.Borderless {
		style := w.Style()
		style.Options.DrawBorder = false
		style.Options.SeparateColumns = false
		style.Options.SeparateFooter = false
		style.Options.SeparateHeader = false
		style.Options.SeparateRows = false
	} else {
		w.Style().Options.SeparateRows = false
	}
	w.Render()
}

func (a *App) printKeyValue(title string, pairs [][2]string) {
	rows := make([][]string, 0, len(pairs))
	for _, p := range pairs {
		rows = append(rows, []string{p[0], p[1]})
	}
	a.printTable(tableOptions{
		Title:   title,
		Headers: []string{"字段", "值"},
		Rows:    rows,
	})
}
