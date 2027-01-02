package sheets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/realtime"
)

// maxProblemsShown caps the failing rows an answer lists; the count says how
// many there are in all.
const maxProblemsShown = 200

// ErrHasProblems: the import was asked for without skipping the failing rows,
// and some rows fail. Nothing was written.
var ErrHasProblems = errors.New("some rows of the file have problems")

// ValidationError lists invalid choices of the wizard ("mapping.sku": "required").
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// Preview is what the wizard shows after the file is chosen.
type Preview struct {
	Headers  []string   `json:"headers"`
	Sample   [][]string `json:"sample"` // the first rows, to recognize the columns
	RowCount int        `json:"row_count"`
	Mapping  Mapping    `json:"mapping"` // the suggested one
	Fields   []string   `json:"fields"`  // the fields a column can be mapped to
}

// ImportResult is what checking or importing a file gives back.
type ImportResult struct {
	Applied           bool         `json:"applied"` // false: only checked
	Rows              int          `json:"rows"`
	Products          int          `json:"products"`
	Entries           int          `json:"entries"` // opening stock movements
	CategoriesCreated []string     `json:"categories_created"`
	ProblemCount      int          `json:"problem_count"`
	Problems          []RowProblem `json:"problems"`
}

type Service struct {
	repo   *Repo
	events realtime.Broadcaster
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// PublishTo makes an import announce the opening stock to the open screens.
func (s *Service) PublishTo(b realtime.Broadcaster) {
	s.events = b
}

func (s *Service) Preview(name string, data []byte) (Preview, error) {
	t, err := ReadTable(name, data)
	if err != nil {
		return Preview{}, err
	}
	sample := make([][]string, 0, 5)
	for i := 0; i < len(t.Rows) && i < 5; i++ {
		sample = append(sample, t.Rows[i].Cells)
	}
	return Preview{Headers: t.Headers, Sample: sample, RowCount: len(t.Rows), Mapping: SuggestMapping(t.Headers), Fields: Fields}, nil
}

// Import checks the file and, unless dryRun, writes it. With skipInvalid the
// rows that pass are written and the failing ones are reported; without it a
// single failing row stops the whole import.
func (s *Service) Import(ctx context.Context, orgID, userID uuid.UUID, name string, data []byte, opts Options, dryRun, skipInvalid bool) (ImportResult, error) {
	t, err := ReadTable(name, data)
	if err != nil {
		return ImportResult{}, err
	}
	skus, barcodes := codesOf(t, opts.Mapping)
	c, err := s.repo.catalog(ctx, orgID, skus, barcodes)
	if err != nil {
		return ImportResult{}, err
	}
	if fields := checkOptions(opts, t.Headers, c); len(fields) > 0 {
		return ImportResult{}, &ValidationError{Fields: fields}
	}

	p := buildPlan(t, opts, c)
	res := ImportResult{
		Rows: p.rows, Products: len(p.products), CategoriesCreated: p.newCategories,
		ProblemCount: len(p.problems), Problems: p.problems,
	}
	if res.CategoriesCreated == nil {
		res.CategoriesCreated = []string{}
	}
	if len(res.Problems) > maxProblemsShown {
		res.Problems = res.Problems[:maxProblemsShown]
	}
	if res.Problems == nil {
		res.Problems = []RowProblem{}
	}
	for _, prod := range p.products {
		for _, st := range prod.Stock {
			if st.Quantity > 0 {
				res.Entries++
			}
		}
	}
	if dryRun {
		return res, nil
	}
	if len(p.problems) > 0 && !skipInvalid {
		return res, ErrHasProblems
	}
	if len(p.products) == 0 {
		return res, nil
	}
	recorded, err := s.repo.apply(ctx, orgID, userID, p)
	if err != nil {
		return ImportResult{}, err
	}
	movements.PublishRecorded(ctx, s.events, orgID, recorded)
	res.Applied = true
	return res, nil
}

// codesOf lists the SKUs (in lowercase) and barcodes of the
// file, to ask the database which ones are taken.
func codesOf(t Table, m Mapping) (skus, barcodes []string) {
	skuCol, hasSKU := m[FieldSKU]
	codeCol, hasCode := m[FieldBarcode]
	for _, row := range t.Rows {
		if hasSKU && skuCol < len(row.Cells) && row.Cells[skuCol] != "" {
			skus = append(skus, strings.ToLower(row.Cells[skuCol]))
		}
		if hasCode && codeCol < len(row.Cells) && row.Cells[codeCol] != "" {
			barcodes = append(barcodes, row.Cells[codeCol])
		}
	}
	return skus, barcodes
}
