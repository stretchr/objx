package objx

import "maps"

// Exclude returns a new Map with the keys in the specified []string
// excluded.
func (m Map) Exclude(exclude []string) Map {
	if len(m) == 0 {
		return Map{}
	}
	// Delete literal keys from a shallow copy, rather than scanning the
	// exclusion list once per entry in the original map.
	result := maps.Clone(m)
	for _, k := range exclude {
		delete(result, k)
	}
	return result
}

// Copy creates a shallow copy of the Obj.
func (m Map) Copy() Map {
	copied := Map{}
	maps.Copy(copied, m)
	return copied
}

// Merge blends the specified map with a copy of this map and returns the result.
//
// Keys that appear in both will be selected from the specified map.
// This method requires that the wrapped object be a map[string]any
func (m Map) Merge(merge Map) Map {
	return m.Copy().MergeHere(merge)
}

// MergeHere blends the specified map with this map and returns the current map.
//
// Keys that appear in both will be selected from the specified map. The original map
// will be modified in place. The receiver must be non-nil; calling MergeHere on a
// nil Map panics. This method requires that the wrapped object be a map[string]any
func (m Map) MergeHere(merge Map) Map {
	if m == nil {
		panic("objx: MergeHere called on nil Map")
	}
	maps.Copy(m, merge)
	return m
}

// Transform builds a new Obj giving the transformer a chance
// to change the keys and values as it goes. This method requires that
// the wrapped object be a map[string]any
func (m Map) Transform(transformer func(key string, value any) (string, any)) Map {
	newMap := Map{}
	for k, v := range m {
		modifiedKey, modifiedVal := transformer(k, v)
		newMap[modifiedKey] = modifiedVal
	}
	return newMap
}

// TransformKeys builds a new map using the specified key mapping.
//
// Unspecified keys will be unaltered.
// This method requires that the wrapped object be a map[string]any
func (m Map) TransformKeys(mapping map[string]string) Map {
	return m.Transform(func(key string, value any) (string, any) {
		if newKey, ok := mapping[key]; ok {
			return newKey, value
		}
		return key, value
	})
}
