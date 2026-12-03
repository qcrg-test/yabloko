package api

import (
	"net/url"
	"strconv"

	"github.com/qcrg-test/yabloko/internal/core"
)

func taskFilters(q url.Values) (filter core.TaskFilters, err error) {
	filter.Category = q.Get("category")
	if len(filter.Category) > 320 || len(q["work_type"]) > 32 {
		return filter, core.ErrInvalid
	}
	for _, value := range q["work_type"] {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id < 1 {
			return filter, core.ErrInvalid
		}
		filter.WorkTypes = append(filter.WorkTypes, id)
	}
	return filter, nil
}

func catalogFilter(q url.Values) (f core.CatalogFilter, err error) {
	f.TaskFilters, err = taskFilters(q)
	if err != nil {
		return f, err
	}
	f.Text, f.District = q.Get("q"), q.Get("district")
	if len(f.Text) > 800 || len(f.District) > 80 {
		return f, core.ErrInvalid
	}
	for name, dest := range map[string]*int64{"from": &f.From, "to": &f.To, "min_points": &f.MinPoints, "max_points": &f.MaxPoints} {
		if !q.Has(name) {
			continue
		}
		*dest, err = strconv.ParseInt(q.Get(name), 10, 64)
		if err != nil || *dest < 1 {
			return f, core.ErrInvalid
		}
	}
	if (f.To > 0 && f.From >= f.To) || (f.MaxPoints > 0 && f.MinPoints > f.MaxPoints) {
		return f, core.ErrInvalid
	}
	for name, dest := range map[string]*bool{"only_free": &f.OnlyFree, "not_enrolled": &f.NotEnrolled} {
		if !q.Has(name) {
			continue
		}
		*dest, err = strconv.ParseBool(q.Get(name))
		if err != nil {
			return f, core.ErrInvalid
		}
	}
	return f, nil
}
