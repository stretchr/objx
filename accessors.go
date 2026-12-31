package objx

import (
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

const (
	// PathSeparator is the character used to separate the elements
	// of the keypath.
	//
	// For example, `location.address.city`
	PathSeparator string = "."

	// arrayAccessRegexString is the regex used to extract the array number
	// from the access path
	arrayAccessRegexString = `^(.+)\[([0-9]+)\]$`

	// mapAccessRegexString is the regex used to extract the map key
	// from the access path
	mapAccessRegexString = `^([^\[]*)\[([^\]]+)\](.*)$`
)

// arrayAccessRegex is the compiled arrayAccessRegexString
var arrayAccessRegex = regexp.MustCompile(arrayAccessRegexString)

// mapAccessRegex is the compiled mapAccessRegexString
var mapAccessRegex = regexp.MustCompile(mapAccessRegexString)

// Get gets the value using the specified selector and
// returns it inside a new Obj object.
//
// If it cannot find the value, Get will return a nil
// value inside an instance of Obj.
//
// Get can only operate directly on map[string]any and []interface.
//
// # Example
//
// To access the title of the third chapter of the second book, do:
//
//	o.Get("books[1].chapters[2].title")
func (m Map) Get(selector string) *Value {
	rawObj, _ := access(m, selector, nil, actionGet)
	return &Value{data: rawObj}
}

// Set sets the value using the specified selector and
// returns the object on which Set was called.
//
// Set operates on Map, map[string]any, and slices. Indexed writes modify
// existing slices in place. Values must be assignable to the slice's element
// type; nil is accepted only for element types that can hold nil. Out-of-range
// indexes and incompatible element values are ignored.
//
// # Example
//
// To set the title of the third chapter of the second book, do:
//
//	o.Set("books[1].chapters[2].title","Time to Go")
func (m Map) Set(selector string, value any) Map {
	access(m, selector, value, actionSet)
	return m
}

// Delete removes map keys or slice elements using each selector in order and
// returns m. It traverses Map, map[string]any, and slices using the same dot and
// bracket notation as Get. Missing paths and out-of-range indexes are ignored.
// Calling Delete with no selectors or on a nil Map is a no-op.
//
// Map keys are deleted in place. Removing a slice element shifts later elements
// down by one, so subsequent selectors use the updated indexes. Slice deletions
// preserve slice types and copy affected slices, including enclosing slices,
// without changing their existing backing arrays. The new slice is stored in
// the nearest enclosing map, which, like every map on the path, is modified in
// place.
//
// # Example
//
// To delete a chapter's title and the draft flag, do:
//
//	o.Delete("books[1].chapters[2].title", "draft")
func (m Map) Delete(selectors ...string) Map {
	for _, selector := range selectors {
		access(m, selector, nil, actionDelete)
	}
	return m
}

// getIndex returns the index, which is hold in s by two branches.
// It also returns s without the index part, e.g. name[1] will return (1, name).
// If no index is found, -1 is returned
func getIndex(s string) (int, string) {
	arrayMatches := arrayAccessRegex.FindStringSubmatch(s)
	if len(arrayMatches) > 0 {
		// Get the key into the map
		selector := arrayMatches[1]
		// Get the index into the array at the key
		// We know this can't fail because arrayMatches[2] is an int for sure
		index, _ := strconv.Atoi(arrayMatches[2])
		return index, selector
	}
	return -1, s
}

type keyOverflowState int

const (
	keyNoOverflow keyOverflowState = iota
	keyRangeError                  // Atoi may return ErrRange before reaching nondigits.
	keyOverflowPending
)

// overflows resolves a pending bracket only when Set would replace a slice.
func (state keyOverflowState) overflows(selector string) bool {
	if state == keyOverflowPending {
		matches := mapAccessRegex.FindStringSubmatch(selector)
		if len(matches) > 0 && matches[1] == "" {
			_, err := strconv.Atoi(matches[2])
			return errors.Is(err, strconv.ErrRange) && isDecimalInteger(matches[2])
		}
		return false
	}
	if state == keyRangeError {
		// getKey leaves the bracket with the range error in selector.
		end := strings.IndexByte(selector, ']')
		return end > 1 && selector[0] == '[' && isDecimalInteger(selector[1:end])
	}
	return false
}

// isDecimalInteger checks the whole token because Atoi may report overflow
// before reaching a trailing nonnumeric character.
func isDecimalInteger(s string) bool {
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// splitIndexes keeps consecutive slice indexes on the current key for
// getIndex, leaving a following map key (including any dots) for the next
// access. For example, "[0][1][k.x]" splits into "[0][1]" and "[k.x]".
func splitIndexes(s string) (string, string) {
	rest := s
	for strings.HasPrefix(rest, "[") {
		token, tail, ok := strings.Cut(rest[1:], "]")
		if !ok || !isDecimalInteger(token) {
			break
		}
		// Out-of-range numbers can be literal map keys.
		if _, err := strconv.Atoi(token); err != nil {
			break
		}
		rest = tail
	}
	return s[:len(s)-len(rest)], rest
}

// getKey returns the current key, the next selector, and overflow metadata.
// A bracket following a consumed key is left pending until needed by Set.
func getKey(s string) (string, string, keyOverflowState) {
	thisSel, nextSel, _ := strings.Cut(s, PathSeparator)
	// A bracket after the first dot belongs to a later key.
	if !strings.Contains(thisSel, "[") {
		return thisSel, nextSel, keyNoOverflow
	}

	mapMatches := mapAccessRegex.FindStringSubmatch(s)
	overflow := keyNoOverflow
	if len(mapMatches) > 0 {
		if _, err := strconv.Atoi(mapMatches[2]); err != nil {
			thisSel = mapMatches[1]
			nextSel = "[" + mapMatches[2] + "]" + mapMatches[3]

			if thisSel == "" {
				indexes, rest := splitIndexes(mapMatches[3])
				thisSel = mapMatches[2] + indexes
				nextSel = rest
				overflow = keyOverflowPending
			} else if errors.Is(err, strconv.ErrRange) {
				overflow = keyRangeError
			}

			nextSel = strings.TrimPrefix(nextSel, ".")
		} else {
			_, rest := splitIndexes(mapMatches[3])
			if strings.HasPrefix(rest, "[") {
				thisSel = strings.TrimSuffix(s, rest)
				nextSel = rest
			}
		}
	}

	return thisSel, nextSel, overflow
}

type accessAction int

const (
	actionGet accessAction = iota
	actionSet
	actionDelete
)

// access accesses the object using the selector and performs the
// appropriate action.
func access(current any, selector string, value any, action accessAction) (any, bool) {
	thisSel, nextSel, overflow := getKey(selector)

	indexes := []int{}
	for strings.Contains(thisSel, "[") {
		prevSel := thisSel
		var index int
		index, thisSel = getIndex(thisSel)
		indexes = append(indexes, index)
		if prevSel == thisSel {
			break
		}
	}

	if curMap, ok := current.(Map); ok {
		current = map[string]any(curMap)
	}
	// get the object in question
	switch current.(type) {
	case map[string]any:
		curMSI := current.(map[string]any)
		if nextSel == "" {
			switch {
			case action == actionSet && len(indexes) == 0:
				curMSI[thisSel] = value
				return nil, true
			case action == actionDelete && len(indexes) == 0:
				delete(curMSI, thisSel)
				return nil, true
			case action == actionDelete:
				updated, ok := deleteSliceIndex(curMSI[thisSel], indexes)
				if ok {
					curMSI[thisSel] = updated
				}
				return nil, ok
			}
		}

		_, ok := curMSI[thisSel].(map[string]any)
		if !ok {
			_, ok = curMSI[thisSel].(Map)
		}

		if len(indexes) == 0 && action == actionSet && (!ok || reflect.ValueOf(curMSI[thisSel]).IsNil()) {
			// An overflowing bracket index is parsed as a map key. Do not
			// replace an existing slice with a map to follow it.
			if reflect.ValueOf(curMSI[thisSel]).Kind() == reflect.Slice && overflow.overflows(nextSel) {
				return nil, false
			}
			// Only install the new map if the rest of the path can be set.
			// A later slice index may be out of range.
			child := map[string]any{}
			if _, ok := access(child, nextSel, value, action); !ok {
				return nil, false
			}
			curMSI[thisSel] = child
			return nil, true
		}

		current, ok = curMSI[thisSel]
		if !ok {
			return nil, false
		}
	default:
		return nil, false
	}

	// do we need to access the item of an array?
	if len(indexes) > 0 {
		num := len(indexes)
		for num > 0 {
			num--
			index := indexes[num]
			indexes = indexes[:num]
			if action == actionSet && nextSel == "" && num == 0 {
				return nil, setSliceIndex(current, index, value)
			}
			item, ok := sliceIndex(current, index)
			if !ok {
				return nil, false
			}
			current = item
		}
		if action == actionSet {
			if v := reflect.ValueOf(current); v.Kind() == reflect.Map && v.IsNil() {
				return nil, false
			}
		}
	}

	if nextSel != "" {
		return access(current, nextSel, value, action)
	}
	return current, true
}

// setSliceIndex assigns to an existing slice element without copying the slice.
func setSliceIndex(current any, index int, value any) bool {
	if array, ok := current.([]any); ok {
		if index < 0 || index >= len(array) {
			return false
		}
		array[index] = value
		return true
	}

	s := reflect.ValueOf(current)
	if s.Kind() != reflect.Slice || index < 0 || index >= s.Len() {
		return false
	}
	element := s.Index(index)
	if value == nil {
		switch element.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
			element.SetZero()
			return true
		default:
			return false
		}
	}

	v := reflect.ValueOf(value)
	if !v.Type().AssignableTo(element.Type()) {
		return false
	}
	element.Set(v)
	return true
}

// deleteSliceIndex copies slices along an index path, which getIndex builds in
// reverse order. Nothing is copied or replaced unless the whole path exists.
func deleteSliceIndex(current any, indexes []int) (any, bool) {
	s := reflect.ValueOf(current)
	if s.Kind() != reflect.Slice {
		return nil, false
	}
	index := indexes[len(indexes)-1]
	if index < 0 || index >= s.Len() {
		return nil, false
	}
	if len(indexes) == 1 {
		out := reflect.MakeSlice(s.Type(), s.Len()-1, s.Len()-1)
		reflect.Copy(out, s.Slice(0, index))
		reflect.Copy(out.Slice(index, out.Len()), s.Slice(index+1, s.Len()))
		return out.Interface(), true
	}
	updated, ok := deleteSliceIndex(s.Index(index).Interface(), indexes[:len(indexes)-1])
	if !ok {
		return nil, false
	}
	out := reflect.MakeSlice(s.Type(), s.Len(), s.Len())
	reflect.Copy(out, s)
	out.Index(index).Set(reflect.ValueOf(updated))
	return out.Interface(), true
}

func sliceIndex(slice any, index int) (any, bool) {
	if array, ok := slice.([]any); ok {
		if index < 0 || index >= len(array) {
			return nil, false
		}
		return array[index], true
	}

	s := reflect.ValueOf(slice)
	if s.Kind() != reflect.Slice || index < 0 || index >= s.Len() {
		return nil, false
	}
	return s.Index(index).Interface(), true
}
