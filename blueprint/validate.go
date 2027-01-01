package blueprint

import (
	"context"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ValidationErrors maps field handles to their validation error messages.
type ValidationErrors map[string][]string

func (e ValidationErrors) HasErrors() bool { return len(e) > 0 }

func (e ValidationErrors) Error() string {
	var parts []string
	for field, msgs := range e {
		parts = append(parts, fmt.Sprintf("%s: %s", field, strings.Join(msgs, ", ")))
	}
	slices.Sort(parts)
	return "blueprint validation failed: " + strings.Join(parts, "; ")
}

// ValidateData validates a Statamic entry/term/global data map against a ResolvedSchema's
// Statamic `validate` rules (required, email, url, numeric, integer, min:N, max:N, in:a,b,c).
// It includes the fields inside grids, groups, replicators and rich text sets.
func ValidateData(schema *ResolvedSchema, data map[string]any) ValidationErrors {
	errs := ValidationErrors{}
	if schema == nil {
		return errs
	}
	validateFields(schema.Fields, data, "", errs)
	return errs
}

func validateFields(fields []ResolvedField, data map[string]any, prefix string, errs ValidationErrors) {
	for _, field := range fields {
		key := prefix + field.Handle
		val, exists := data[field.Handle]
		empty := IsEmpty(val)
		// Resolving a blueprint has already loaded its fieldsets.
		for _, row := range field.rows(context.Background(), key, val) {
			validateFields(row.fields, row.data, row.path+".", errs)
		}

		for _, ruleStr := range field.Validate {
			name, param, _ := strings.Cut(ruleStr, ":")
			name = strings.ToLower(strings.TrimSpace(name))

			switch name {
			case "required":
				if !exists || empty {
					errs[key] = append(errs[key], fmt.Sprintf("The %s field is required.", field.Display))
				}
			case "email":
				if !empty {
					if s, ok := val.(string); !ok {
						errs[key] = append(errs[key], fmt.Sprintf("The %s field must be a valid email address.", field.Display))
					} else if _, err := mail.ParseAddress(s); err != nil {
						errs[key] = append(errs[key], fmt.Sprintf("The %s field must be a valid email address.", field.Display))
					}
				}
			case "url":
				if !empty {
					s, ok := val.(string)
					if !ok {
						errs[key] = append(errs[key], fmt.Sprintf("The %s field must be a valid URL.", field.Display))
					} else if u, err := url.ParseRequestURI(s); err != nil || u.Scheme == "" || u.Host == "" {
						errs[key] = append(errs[key], fmt.Sprintf("The %s field must be a valid URL.", field.Display))
					}
				}
			case "numeric":
				if !empty {
					if _, ok := toFloat(val); !ok {
						errs[key] = append(errs[key], fmt.Sprintf("The %s field must be a number.", field.Display))
					}
				}
			case "integer":
				if !empty {
					if _, ok := toInt(val); !ok {
						errs[key] = append(errs[key], fmt.Sprintf("The %s field must be an integer.", field.Display))
					}
				}
			case "min":
				if !empty {
					limit, err := strconv.ParseFloat(param, 64)
					if err == nil {
						if n, ok := toFloat(val); ok && comparesNumber(field.Type, val) {
							if n < limit {
								errs[key] = append(errs[key], fmt.Sprintf("The %s field must be at least %s.", field.Display, param))
							}
						} else if s, ok := val.(string); ok && float64(len([]rune(s))) < limit {
							errs[key] = append(errs[key], fmt.Sprintf("The %s field must be at least %s characters.", field.Display, param))
						} else if arr, ok := val.([]any); ok && float64(len(arr)) < limit {
							errs[key] = append(errs[key], fmt.Sprintf("The %s field must have at least %s items.", field.Display, param))
						}
					}
				}
			case "max":
				if !empty {
					limit, err := strconv.ParseFloat(param, 64)
					if err == nil {
						if n, ok := toFloat(val); ok && comparesNumber(field.Type, val) {
							if n > limit {
								errs[key] = append(errs[key], fmt.Sprintf("The %s field must not be greater than %s.", field.Display, param))
							}
						} else if s, ok := val.(string); ok && float64(len([]rune(s))) > limit {
							errs[key] = append(errs[key], fmt.Sprintf("The %s field must not be greater than %s characters.", field.Display, param))
						} else if arr, ok := val.([]any); ok && float64(len(arr)) > limit {
							errs[key] = append(errs[key], fmt.Sprintf("The %s field must not have more than %s items.", field.Display, param))
						}
					}
				}
			case "in":
				if !empty {
					allowed := strings.Split(param, ",")
					if !slices.Contains(allowed, fmt.Sprint(val)) {
						errs[key] = append(errs[key], fmt.Sprintf("The selected %s is invalid.", field.Display))
					}
				}
			}
		}
	}
}

// comparesNumber reports whether min and max apply to the value itself and not to
// the length of its text. Types from other packages decide by what they store.
func comparesNumber(kind string, val any) bool {
	if kind == "integer" || kind == "float" || kind == "range" {
		return true
	}
	_, isText := val.(string)
	return !isText && !slices.Contains(CoreFieldtypes, kind)
}

// IsEmpty reports whether a field has nothing in it. Zero and false are values.
func IsEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	default:
		return false
	}
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func toInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if n == float64(int64(n)) {
			return int64(n), true
		}
		return 0, false
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}
