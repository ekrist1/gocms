package blueprint

import (
	"context"
	"errors"
	"maps"

	"github.com/ekrist1/gocms/field"
)

// Check runs the checks of custom field types on data, and puts the values they
// return in it. Refused values stay as they are, with a message in errs. Fields
// that already have a message are skipped. It includes the fields inside grids,
// groups, replicators and rich text sets, whose messages have the path to the
// value as their key, such as "blocks.0.title".
func Check(ctx context.Context, schema *ResolvedSchema, data map[string]any, errs ValidationErrors) error {
	if schema == nil {
		return nil
	}
	return check(ctx, field.From(ctx), schema.Fields, data, "", errs)
}

func check(ctx context.Context, types *field.Types, fields []ResolvedField, data map[string]any, prefix string, errs ValidationErrors) error {
	for _, f := range fields {
		key, value := prefix+f.Handle, data[f.Handle]
		if IsEmpty(value) || len(errs[key]) > 0 {
			continue
		}
		for _, row := range f.rows(ctx, key, value) {
			if err := check(ctx, types, row.fields, row.data, row.path+".", errs); err != nil {
				return err
			}
		}
		t, ok := types.Get(f.Type)
		if !ok || t.Check == nil {
			continue
		}
		checked, err := t.Check(ctx, t.Field(f.Handle, f.Display, f.Raw), value)
		if invalid, ok := errors.AsType[field.InvalidError](err); ok {
			errs[key] = []string{string(invalid)}
			continue
		}
		if err != nil {
			return err
		}
		data[f.Handle] = checked
	}
	return nil
}

// Validate runs the checks of custom field types and then the blueprint's rules.
func Validate(ctx context.Context, schema *ResolvedSchema, data map[string]any) (ValidationErrors, error) {
	return ValidateWith(ctx, schema, data, nil)
}

// ValidateWith is Validate for a record that stores some fields outside data,
// such as the slug of a term.
func ValidateWith(ctx context.Context, schema *ResolvedSchema, data, columns map[string]any) (ValidationErrors, error) {
	errs := ValidationErrors{}
	if err := Check(ctx, schema, data, errs); err != nil {
		return nil, err
	}
	all := maps.Clone(data)
	if all == nil {
		all = map[string]any{}
	}
	maps.Copy(all, columns)
	errs.Add(ValidateData(schema, all))
	return errs, nil
}

// Add copies messages for fields that don't have any yet.
func (e ValidationErrors) Add(more ValidationErrors) {
	for handle, messages := range more {
		if len(e[handle]) == 0 {
			e[handle] = messages
		}
	}
}
