package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestValidateStruct(t *testing.T) {
	t.Parallel()

	type item struct {
		Name  string `validate:"required"`
		Notes string
	}

	type wrapper struct {
		At       time.Time `validate:"required"`
		Items    []*item   `validate:"required,dive"`
		Optional []*item   `validate:"omitempty,dive"`
		Skipped  string    `validate:"-"`
		URLs     []string  `validate:"required"`
	}

	valid := func() *wrapper {
		return &wrapper{
			At:    time.Now(),
			Items: []*item{{Name: "a"}},
			URLs:  []string{"https://example.com"},
		}
	}

	t.Run("Valid", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, validateStruct(valid()))
	})

	t.Run("EmptySlicesAreSet", func(t *testing.T) {
		t.Parallel()

		w := valid()
		w.Items = []*item{}
		w.URLs = []string{}
		require.NoError(t, validateStruct(w))
	})

	t.Run("MissingFields", func(t *testing.T) {
		t.Parallel()

		require.EqualError(t, validateStruct(&wrapper{}),
			"wrapper.At is required\nwrapper.Items is required\nwrapper.URLs is required")
	})

	t.Run("Dive", func(t *testing.T) {
		t.Parallel()

		w := valid()
		w.Items = append(w.Items, &item{})
		w.Optional = []*item{{}}
		require.EqualError(t, validateStruct(w),
			"wrapper.Items[1].Name is required\nwrapper.Optional[0].Name is required")
	})
}
