
package pagination

import (
	"net/url"
	"strconv"
)

type Page struct {
	Number int
	Limit  int
}


func Parse(query url.Values, limitParam string, defaultLimit, maxLimit int) Page {
	page := Page{Number: 1, Limit: defaultLimit}
	if n, err := strconv.Atoi(query.Get("page")); err == nil && n > 0 {
		page.Number = n
	}
	if limitParam != "" {
		if n, err := strconv.Atoi(query.Get(limitParam)); err == nil && n > 0 {
			page.Limit = n
		}
	}
	return Normalize(page.Number, page.Limit, defaultLimit, maxLimit)
}


func Normalize(number, limit, defaultLimit, maxLimit int) Page {
	if defaultLimit < 1 {
		defaultLimit = 1
	}
	if number < 1 {
		number = 1
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if maxLimit > 0 && limit > maxLimit {
		limit = maxLimit
	}
	return Page{Number: number, Limit: limit}
}

func (p Page) Offset() int {
	return (p.Number - 1) * p.Limit
}

func (p Page) TotalPages(total int) int {
	if total <= 0 || p.Limit <= 0 {
		return 1
	}
	return (total + p.Limit - 1) / p.Limit
}



func (p Page) Clamp(total int) Page {
	maxPage := p.TotalPages(total)
	if p.Number > maxPage {
		p.Number = maxPage
	}
	return p
}
