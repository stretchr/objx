package objx_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/objx"
)

func TestExclude(t *testing.T) {
	m := objx.Map{
		"name":   "Mat",
		"age":    29,
		"secret": "ABC",
	}

	excluded := m.Exclude([]string{"secret"})

	assert.Equal(t, m["name"], excluded["name"])
	assert.Equal(t, m["age"], excluded["age"])
	assert.False(t, excluded.Has("secret"), "secret should be excluded")
}

func TestExcludeKeepsSource(t *testing.T) {
	var empty objx.Map
	got := empty.Exclude([]string{"missing"})
	require.NotNil(t, got)
	got["new"] = 1
	assert.Equal(t, 1, got["new"])

	m := objx.Map{"a": 1, "a.b": 2, "items[0]": 3}
	result := m.Exclude([]string{"a.b", "missing", "a.b"})
	assert.Equal(t, objx.Map{"a": 1, "items[0]": 3}, result)
	result["a"] = 4
	assert.Equal(t, objx.Map{"a": 1, "a.b": 2, "items[0]": 3}, m)
}

func BenchmarkExclude(b *testing.B) {
	for _, tc := range []struct{ size, remove int }{{8, 1}, {1024, 1}, {1024, 512}, {1024, 1024}} {
		b.Run(strconv.Itoa(tc.size)+"/"+strconv.Itoa(tc.remove), func(b *testing.B) {
			m := make(objx.Map, tc.size)
			keys := make([]string, tc.remove)
			for i := range tc.size {
				k := strconv.Itoa(i)
				m[k] = i
				if i < tc.remove {
					keys[i] = k
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				m.Exclude(keys)
			}
		})
	}
}

func TestCopy(t *testing.T) {
	m1 := objx.Map{
		"name":     "Tyler",
		"location": "UT",
	}

	m2 := m1.Copy()
	require.NotNil(t, m2)
	m2["name"] = "Mat"

	assert.Equal(t, m1.Get("name").Str(), "Tyler")
	assert.Equal(t, m2.Get("name").Str(), "Mat")
}

func TestMerge(t *testing.T) {
	m1 := objx.Map{
		"name": "Mat",
	}
	m2 := objx.Map{
		"name":     "Tyler",
		"location": "UT",
	}

	merged := m1.Merge(m2)

	assert.Equal(t, merged.Get("name").Str(), m2.Get("name").Str())
	assert.Equal(t, merged.Get("location").Str(), m2.Get("location").Str())
	assert.Empty(t, m1.Get("location").Str())
}

func TestMergeHere(t *testing.T) {
	m1 := objx.Map{
		"name": "Mat",
	}
	m2 := objx.Map{
		"name":     "Tyler",
		"location": "UT",
	}

	merged := m1.MergeHere(m2)

	assert.Equal(t, m1, merged, "With MergeHere, it should return the first modified map")
	assert.Equal(t, merged.Get("name").Str(), m2.Get("name").Str())
	assert.Equal(t, merged.Get("location").Str(), m2.Get("location").Str())
	assert.Equal(t, merged.Get("location").Str(), m1.Get("location").Str())
}

func TestTransform(t *testing.T) {
	m := objx.Map{
		"name":     "Mat",
		"location": "UK",
	}
	r := m.Transform(keyToUpper)
	assert.Equal(t, objx.Map{
		"NAME":     "Mat",
		"LOCATION": "UK",
	}, r)
}

func TestTransformKeys(t *testing.T) {
	m := objx.Map{
		"a": "1",
		"b": "2",
		"c": "3",
	}
	mapping := map[string]string{
		"a": "d",
		"b": "e",
	}
	r := m.TransformKeys(mapping)
	assert.Equal(t, objx.Map{
		"c": "3",
		"d": "1",
		"e": "2",
	}, r)
}

func TestMergeHere_NilMap(t *testing.T) {
	var m objx.Map
	for _, merge := range []objx.Map{{"a": 1}, nil} {
		func() {
			defer func() {
				assert.Equal(t, "objx: MergeHere called on nil Map", recover())
			}()
			m.MergeHere(merge)
		}()
	}
}

func keyToUpper(s string, v any) (string, any) {
	return strings.ToUpper(s), v
}
