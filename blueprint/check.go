package blueprint

import (
	"context"
	"errors"

	"github.com/ekrist1/gocms/field"
)

// Check runs the checks of custom field types on data, and puts the values they
// return in it. Refused values stay as they are, with a message in errs. Fields
// that already have a message are skipped.
func Check(ctx context.Context, schema *ResolvedSchema, data map[string]any, errs ValidationErrors) error {
	if schema == nil {
		return nil
	}
	types := field.From(ctx)
	for _, f := range schema.Fields {
		t, ok := types.Get(f.Type)
		value := data[f.Handle]
		if !ok || t.Check == nil || IsEmpty(value) || len(errs[f.Handle]) > 0 {
			continue
		}
		checked, err := t.Check(ctx, t.Field(f.Handle, f.Display, f.Raw), value)
		if invalid, ok := errors.AsType[field.InvalidError](err); ok {
			errs[f.Handle] = []string{string(invalid)}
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
	errs := ValidationErrors{}
	if err := Check(ctx, schema, data, errs); err != nil {
		return nil, err
	}
	errs.Add(ValidateData(schema, data))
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
