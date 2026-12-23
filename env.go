package main

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
)

// decodeEnv sets the fields of the struct v points to from environment
// variables, as named by their `env` tags. A tag may give a default for when
// the variable is unset or empty:
//
//	Port int `env:"PORT,default=5002"`
//
// Supported field types are string, int, and bool.
func decodeEnv(v any) error {
	val := reflect.ValueOf(v).Elem()
	t := val.Type()

	for i := range t.NumField() {
		field := t.Field(i)
		tag, ok := field.Tag.Lookup("env")
		if !ok {
			continue
		}

		name, opts, _ := strings.Cut(tag, ",")
		value := os.Getenv(name)
		if value == "" && opts != "" {
			defaultValue, ok := strings.CutPrefix(opts, "default=")
			if !ok {
				panic(fmt.Sprintf("unsupported env tag option %q on %s", opts, field.Name))
			}
			value = defaultValue
		}
		if value == "" {
			continue
		}

		fieldVal := val.Field(i)
		switch fieldVal.Kind() { //nolint:exhaustive // other kinds panic in default
		case reflect.Bool:
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("invalid boolean for %s: %q", name, value)
			}
			fieldVal.SetBool(b)

		case reflect.Int:
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid integer for %s: %q", name, value)
			}
			fieldVal.SetInt(int64(n))

		case reflect.String:
			fieldVal.SetString(value)

		default:
			panic(fmt.Sprintf("unsupported env field type %s on %s", fieldVal.Type(), field.Name))
		}
	}

	return nil
}
