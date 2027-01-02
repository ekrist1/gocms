package cp

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

func (c *Controller) ExportRedirects(r *web.Request) *web.Response {
	rows, err := model.Query[models.Redirect]().OrderBy("source").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	var body strings.Builder
	w := csv.NewWriter(&body)
	w.Write([]string{"source", "destination", "response_code", "enabled", "description", "match_type", "site"})
	for _, row := range rows {
		fields := []string{row.Source, row.Destination, strconv.FormatInt(row.Type, 10), strconv.FormatBool(row.Enabled), csvString(row.Description), row.MatchType, csvString(row.Site)}
		for i, v := range fields {
			// Quote spreadsheet formulas and escape literal leading apostrophes.
			if csvEscape(v) {
				fields[i] = "'" + v
			}
		}
		w.Write(fields)
	}
	w.Flush()
	return web.Text(body.String()).WithHeader("Content-Type", "text/csv; charset=utf-8").WithHeader("Content-Disposition", `attachment; filename="redirects.csv"`)
}

func csvEscape(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(s, "'") || len(trimmed) > 0 && strings.ContainsRune("=+-@", rune(trimmed[0]))
}

func csvString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (c *Controller) ImportRedirects(r *web.Request) *web.Response {
	var form struct {
		File *web.Upload `json:"file"`
		CSV  string      `json:"csv"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	var source io.Reader = strings.NewReader(form.CSV)
	if form.File != nil {
		f, err := form.File.Open()
		if err != nil {
			return web.Fail(err)
		}
		defer f.Close()
		source = f
	}
	reader := csv.NewReader(source)
	header, err := reader.Read()
	if err != nil {
		return web.Text("Choose a CSV with a header row.").WithStatus(422)
	}
	columns := map[string]bool{}
	for i, v := range header {
		header[i] = strings.TrimSpace(strings.TrimPrefix(v, "\ufeff"))
		columns[header[i]] = true
	}
	if !columns["source"] || !columns["destination"] {
		return web.Text("Include source and destination columns.").WithStatus(422)
	}
	var problem string
	err = db.Transaction(r, func(ctx context.Context) error {
		for line := 2; ; line++ {
			record, err := reader.Read()
			if errors.Is(err, io.EOF) {
				return nil
			}
			reject := func(msg string) error { problem = fmt.Sprintf("Row %d. %s", line, msg); return errors.New(problem) }
			if err != nil {
				return reject("Check the CSV format.")
			}
			fields := map[string]string{}
			for i, v := range record {
				if raw, ok := strings.CutPrefix(v, "'"); ok && csvEscape(raw) {
					v = raw
				}
				fields[header[i]] = v
			}
			site := fields["site"]
			query := model.Query[models.Redirect]().WhereEq("source", strings.TrimSpace(fields["source"]))
			if site == "" {
				query = query.WhereNull("site")
			} else {
				query = query.WhereEq("site", site)
			}
			old, err := query.First(ctx)
			create := db.IsNotFound(err)
			if err != nil && !create {
				return err
			}
			rule := RedirectForm{Source: fields["source"], Destination: fields["destination"], Type: old.Type, MatchType: old.MatchType, Description: csvString(old.Description)}
			enabled := create || old.Enabled
			if columns["description"] {
				rule.Description = fields["description"]
			}
			if columns["match_type"] {
				rule.MatchType = fields["match_type"]
			}
			if columns["response_code"] {
				rule.Type, err = strconv.ParseInt(fields["response_code"], 10, 64)
				if err != nil {
					return reject("Invalid response code.")
				}
			}
			if columns["enabled"] {
				enabled, err = strconv.ParseBool(fields["enabled"])
				if err != nil {
					return reject("Use true or false for enabled.")
				}
			}
			if msg := rule.Prepare(); msg != "" {
				return reject(msg)
			}
			if create {
				rec := models.Redirect{Source: rule.Source, Destination: rule.Destination, MatchType: rule.MatchType, Type: rule.Type, Description: &rule.Description, Enabled: enabled}
				if site != "" {
					rec.Site = &site
				}
				err = model.Create(ctx, &rec)
			} else {
				err = model.Update(ctx, &old, db.Values{"destination": rule.Destination, "type": rule.Type, "match_type": rule.MatchType, "description": &rule.Description, "enabled": enabled, "entry_id": nil})
			}
			if err != nil {
				return err
			}
		}
	})
	if problem != "" {
		c.flashError(r, problem+" Import rolled back.")
	} else if err != nil {
		return web.Fail(err)
	} else {
		c.flash(r, "Redirects imported.")
	}
	return web.Redirect(c.CPPrefix + "/redirects")
}
