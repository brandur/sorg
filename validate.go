package main

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// validateStruct checks a struct against the `validate` tags on its fields,
// returning an error that names every field that fails. Supported tags are:
//
//   - `required`: the field must be set. A slice, map, or pointer must be
//     non-nil, and anything else must be non-zero.
//   - `dive`: each element of a slice is checked too, which for structs (or
//     pointers to them) means checking their own tags. Combine it with
//     `required` or `omitempty`, the latter of which skips an empty slice.
//   - `-`: the field is skipped.
//
// Fields holding a struct are checked even without a tag.
func validateStruct(v any) error {
	val := reflect.ValueOf(v)
	var errs []error
	validateValue(val, indirectType(val.Type()).Name(), &errs)
	return errors.Join(errs...)
}

func indirectType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// validateValue checks a struct, or a pointer to one, appending an error for
// each failing field. Anything else is ignored.
func validateValue(val reflect.Value, path string, errs *[]error) {
	for val.Kind() == reflect.Pointer || val.Kind() == reflect.Interface {
		if val.IsNil() {
			return
		}
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return
	}

	t := val.Type()
	for i := range t.NumField() {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}

		tag := field.Tag.Get("validate")
		if tag == "-" {
			continue
		}

		fieldPath := path + "." + field.Name
		fieldVal := val.Field(i)

		var required, omitEmpty, dive bool
		if tag != "" {
			for opt := range strings.SplitSeq(tag, ",") {
				switch opt {
				case "dive":
					dive = true
				case "omitempty":
					omitEmpty = true
				case "required":
					required = true
				default:
					panic(fmt.Sprintf("unsupported validate tag %q on %s", opt, fieldPath))
				}
			}
		}

		if !hasValue(fieldVal) {
			if required {
				*errs = append(*errs, fmt.Errorf("%s is required", fieldPath))
			}
			continue
		}

		switch {
		case dive:
			if fieldVal.Kind() != reflect.Slice {
				panic("dive used on non-slice " + fieldPath)
			}
			if omitEmpty && fieldVal.Len() == 0 {
				continue
			}
			for j := range fieldVal.Len() {
				validateValue(fieldVal.Index(j), fieldPath+"["+strconv.Itoa(j)+"]", errs)
			}

		case indirectType(field.Type).Kind() == reflect.Struct:
			validateValue(fieldVal, fieldPath, errs)
		}
	}
}

// hasValue reports whether a field is set for the purposes of `required`.
func hasValue(val reflect.Value) bool {
	switch val.Kind() { //nolint:exhaustive // everything else is zero or not
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !val.IsNil()
	default:
		return !val.IsZero()
	}
}
