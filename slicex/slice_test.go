package slicex_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/ridge-sh/kit/slicex"
)

func TestMap(t *testing.T) {
	got := slicex.Map([]int{1, 2, 3}, strconv.Itoa)
	want := []string{"1", "2", "3"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMapKeepsOrder(t *testing.T) {
	got := slicex.Map([]int{3, 1, 2}, func(n int) int { return n * 10 })
	want := []int{30, 10, 20}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMapEmpty(t *testing.T) {
	for name, in := range map[string][]int{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			got := slicex.Map(in, strconv.Itoa)
			if got == nil {
				t.Fatal("expected non-nil slice")
			}
			if len(got) != 0 {
				t.Fatalf("expected empty slice, got %v", got)
			}
			b, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != "[]" {
				t.Fatalf("got JSON %s, want []", b)
			}
		})
	}
}

func TestMapStructs(t *testing.T) {
	type user struct{ name string }
	type dto struct{ Name string }
	toDTO := func(u user) dto { return dto{Name: u.name} }

	got := slicex.Map([]user{{"jane"}, {"john"}}, toDTO)
	want := []dto{{"jane"}, {"john"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
