package shaheen

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// FilterOp identifies supported Simurgh Protocol v1.6.0 filter operators.
type FilterOp string

const (
	OpEq  FilterOp = "eq"
	OpNeq FilterOp = "neq"
	OpGt  FilterOp = "gt"
	OpGte FilterOp = "gte"
	OpLt  FilterOp = "lt"
	OpLte FilterOp = "lte"
	OpIn  FilterOp = "in"
)

// FilterCondition represents a single parsed filter predicate from query params.
type FilterCondition struct {
	Field  string
	Op     FilterOp
	Value  string
	Values []string
}

// SortSpec represents a parsed sort directive (`field` or `-field`).
type SortSpec struct {
	Field string
	Desc  bool
}

// ListParams holds normalized pagination, search, sort, and filter inputs for a
// collection list endpoint.
type ListParams struct {
	Page    int
	PerPage int
	Search  string
	Sort    SortSpec
	Filters []FilterCondition
}

// ParseListParams parses Simurgh list query parameters from an HTTP request.
func ParseListParams(r *http.Request, defaultPerPage, maxPerPage int, defaultSort string) (ListParams, error) {
	if r == nil || r.URL == nil {
		return ParseListValues(nil, defaultPerPage, maxPerPage, defaultSort)
	}
	return ParseListValues(r.URL.Query(), defaultPerPage, maxPerPage, defaultSort)
}

// ParseListValues parses Simurgh list query parameters from url.Values.
func ParseListValues(q url.Values, defaultPerPage, maxPerPage int, defaultSort string) (ListParams, error) {
	if defaultPerPage < 1 {
		defaultPerPage = 15
	}
	if maxPerPage < 1 {
		maxPerPage = 100
	}
	if defaultPerPage > maxPerPage {
		defaultPerPage = maxPerPage
	}

	params := ListParams{
		Page:    1,
		PerPage: defaultPerPage,
	}

	var fieldErrs FieldErrors

	if rawPage := strings.TrimSpace(q.Get("page")); rawPage != "" {
		page, err := strconv.Atoi(rawPage)
		if err != nil || page < 1 {
			fieldErrs.Add("page", "page must be a positive integer")
		} else {
			params.Page = page
		}
	}

	if rawPerPage := strings.TrimSpace(q.Get("per_page")); rawPerPage != "" {
		perPage, err := strconv.Atoi(rawPerPage)
		if err != nil || perPage < 1 {
			fieldErrs.Add("per_page", "per_page must be a positive integer")
		} else {
			if perPage > maxPerPage {
				perPage = maxPerPage
			}
			params.PerPage = perPage
		}
	}

	params.Search = strings.TrimSpace(q.Get("search"))

	sortExpr := strings.TrimSpace(q.Get("sort"))
	if sortExpr == "" {
		sortExpr = strings.TrimSpace(defaultSort)
	}
	if strings.HasPrefix(sortExpr, "-") {
		params.Sort = SortSpec{
			Field: strings.TrimSpace(strings.TrimPrefix(sortExpr, "-")),
			Desc:  true,
		}
	} else {
		params.Sort = SortSpec{
			Field: sortExpr,
			Desc:  false,
		}
	}

	for key, values := range q {
		if !strings.HasPrefix(key, "filter[") {
			continue
		}
		if !strings.HasSuffix(key, "]") {
			fieldErrs.Add(key, "malformed filter parameter")
			continue
		}
		inner := key[len("filter[") : len(key)-1]
		if inner == "" {
			fieldErrs.Add(key, "filter field name cannot be empty")
			continue
		}

		if field, opRaw, hasOp := strings.Cut(inner, "]["); hasOp {
			if field == "" || opRaw == "" || strings.ContainsAny(field, "[]") || strings.ContainsAny(opRaw, "[]") {
				fieldErrs.Add(key, "malformed filter operator syntax")
				continue
			}
			op, ok := parseFilterOp(opRaw)
			if !ok {
				fieldErrs.Add(key, "unsupported filter operator: "+opRaw)
				continue
			}
			val := ""
			if len(values) > 0 {
				val = strings.TrimSpace(values[0])
			}
			if val == "" {
				continue
			}
			params.Filters = append(params.Filters, FilterCondition{
				Field: field,
				Op:    op,
				Value: val,
			})
			continue
		}

		if strings.ContainsAny(inner, "[]") {
			fieldErrs.Add(key, "malformed filter field syntax")
			continue
		}

		// Expand comma-separated values across repeated parameters into OpIn or OpEq.
		var items []string
		for _, raw := range values {
			for part := range strings.SplitSeq(raw, ",") {
				trimmed := strings.TrimSpace(part)
				if trimmed != "" {
					items = append(items, trimmed)
				}
			}
		}
		switch len(items) {
		case 0:
			continue
		case 1:
			params.Filters = append(params.Filters, FilterCondition{
				Field: inner,
				Op:    OpEq,
				Value: items[0],
			})
		default:
			params.Filters = append(params.Filters, FilterCondition{
				Field:  inner,
				Op:     OpIn,
				Values: items,
			})
		}
	}

	// Keep filter slice order deterministic across Go's randomized map iteration.
	slices.SortFunc(params.Filters, func(a, b FilterCondition) int {
		if c := cmp.Compare(a.Field, b.Field); c != 0 {
			return c
		}
		return cmp.Compare(a.Op, b.Op)
	})

	if fieldErrs.HasErrors() {
		return ListParams{}, NewValidationError("Invalid query parameters", fieldErrs)
	}
	return params, nil
}

func parseFilterOp(raw string) (FilterOp, bool) {
	switch FilterOp(raw) {
	case OpEq, OpNeq, OpGt, OpGte, OpLt, OpLte:
		return FilterOp(raw), true
	default:
		return "", false
	}
}
