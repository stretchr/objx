package objx

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// SignatureSeparator is the character that is used to
// separate the Base64 string from the security signature.
const SignatureSeparator = "_"

// urlValuesSliceKeySuffix is the character that is used to
// specify a suffix for slices parsed by URLValues.
// If the suffix is set to "[i]", then the index of the slice
// is used in place of i
// Ex: Suffix "[]" would have the form a[]=b&a[]=c
// OR Suffix "[i]" would have the form a[0]=b&a[1]=c
// OR Suffix "" would have the form a=b&a=c
var urlValuesSliceKeySuffix = "[]"

const (
	URLValuesSliceKeySuffixEmpty = ""
	URLValuesSliceKeySuffixArray = "[]"
	URLValuesSliceKeySuffixIndex = "[i]"
)

// SetURLValuesSliceKeySuffix sets the character that is used to
// specify a suffix for slices parsed by URLValues.
// If the suffix is set to "[i]", then the index of the slice
// is used in place of i
// Ex: Suffix "[]" would have the form a[]=b&a[]=c
// OR Suffix "[i]" would have the form a[0]=b&a[1]=c
// OR Suffix "" would have the form a=b&a=c
func SetURLValuesSliceKeySuffix(s string) error {
	if s == URLValuesSliceKeySuffixEmpty || s == URLValuesSliceKeySuffixArray || s == URLValuesSliceKeySuffixIndex {
		urlValuesSliceKeySuffix = s
		return nil
	}

	return errors.New("objx: invalid URLValuesSliceKeySuffix provided")
}

// JSON converts the contained object to a JSON string
// representation
func (m Map) JSON() (string, error) {
	result, err := json.Marshal(cleanUpForJSON(m))
	if err != nil {
		err = errors.New("objx: JSON encode failed with: " + err.Error())
	}
	return string(result), err
}

func cleanUpInterfaceArray(in []any, depth int) []any {
	if in == nil {
		return nil
	}
	result := make([]any, len(in))
	for i, v := range in {
		result[i] = cleanUp(v, depth+1)
	}
	return result
}

func cleanUpInterfaceMap(in map[any]any, depth int) Map {
	if in == nil {
		return nil
	}
	result := Map{}
	for k, v := range in {
		result[fmt.Sprintf("%v", k)] = cleanUp(v, depth+1)
	}
	return result
}

func cleanUpStringMap(in map[string]any, depth int) Map {
	if in == nil {
		return nil
	}
	result := Map{}
	for k, v := range in {
		result[k] = cleanUp(v, depth+1)
	}
	return result
}

func cleanUpMSIArray(in []map[string]any, depth int) []Map {
	if in == nil {
		return nil
	}
	result := make([]Map, len(in))
	for i, v := range in {
		result[i] = cleanUpStringMap(v, depth+1)
	}
	return result
}

func cleanUpMapArray(in []Map, depth int) []Map {
	if in == nil {
		return nil
	}
	result := make([]Map, len(in))
	for i, v := range in {
		result[i] = cleanUpStringMap(v, depth+1)
	}
	return result
}

func cleanUpInterfaceMapArray(in []map[any]any, depth int) []Map {
	if in == nil {
		return nil
	}
	result := make([]Map, len(in))
	for i, v := range in {
		result[i] = cleanUpInterfaceMap(v, depth+1)
	}
	return result
}

// maxCleanUpDepth bounds cleanUp's recursion so that a cyclic value cannot
// overflow the stack.
const maxCleanUpDepth = 1000

// cleanUpTooDeep is the panic value cleanUp uses to abandon the whole walk.
type cleanUpTooDeep struct{}

// cleanUpForJSON cleans m for encoding. Past maxCleanUpDepth it stops and
// returns m unchanged, so encoding/json reports a cycle as an error. Stopping
// the whole walk keeps a value with several back-references from branching
// exponentially.
func cleanUpForJSON(m Map) (cleaned Map) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(cleanUpTooDeep); !ok {
				panic(r)
			}
			cleaned = m
		}
	}()
	return cleanUpStringMap(m, 0)
}

func cleanUp(v any, depth int) any {
	if depth > maxCleanUpDepth {
		panic(cleanUpTooDeep{})
	}
	switch v := v.(type) {
	case []any:
		return cleanUpInterfaceArray(v, depth)
	case []map[string]any:
		return cleanUpMSIArray(v, depth)
	case []map[any]any:
		return cleanUpInterfaceMapArray(v, depth)
	case map[any]any:
		return cleanUpInterfaceMap(v, depth)
	case map[string]any:
		return cleanUpStringMap(v, depth)
	case Map:
		return cleanUpStringMap(v, depth)
	case []Map:
		return cleanUpMapArray(v, depth)
	default:
		return v
	}
}

// MustJSON converts the contained object to a JSON string
// representation and panics if there is an error
func (m Map) MustJSON() string {
	result, err := m.JSON()
	if err != nil {
		panic(err.Error())
	}
	return result
}

// Base64 converts the contained object to a Base64 string
// representation of the JSON string representation
func (m Map) Base64() (string, error) {
	var buf bytes.Buffer

	jsonData, err := m.JSON()
	if err != nil {
		return "", err
	}

	encoder := base64.NewEncoder(base64.StdEncoding, &buf)
	_, _ = encoder.Write([]byte(jsonData))
	_ = encoder.Close()

	return buf.String(), nil
}

// MustBase64 converts the contained object to a Base64 string
// representation of the JSON string representation and panics
// if there is an error
func (m Map) MustBase64() string {
	result, err := m.Base64()
	if err != nil {
		panic(err.Error())
	}
	return result
}

// SignedBase64 converts the contained object to a Base64 string
// representation of the JSON string representation and signs it
// using the provided key.
func (m Map) SignedBase64(key string) (string, error) {
	base64, err := m.Base64()
	if err != nil {
		return "", err
	}

	sig := HashWithKey(base64, key)
	return base64 + SignatureSeparator + sig, nil
}

// MustSignedBase64 converts the contained object to a Base64 string
// representation of the JSON string representation and signs it
// using the provided key and panics if there is an error
func (m Map) MustSignedBase64(key string) string {
	result, err := m.SignedBase64(key)
	if err != nil {
		panic(err.Error())
	}
	return result
}

/*
	URL Query
	------------------------------------------------
*/

// URLValues creates a url.Values object from an Obj. This
// function requires that the wrapped object be a map[string]any
//
// Only the URLValuesSliceKeySuffixIndex suffix keeps slices of maps
// decodable: with the other suffixes every element shares the same keys,
// so which values belong to which element is lost.
func (m Map) URLValues() url.Values {
	vals := make(url.Values)

	m.parseURLValues(m, vals, "")

	return vals
}

func (m Map) parseURLValues(queryMap Map, vals url.Values, key string) {
	for k, v := range queryMap {
		fullKey := k
		if key != "" {
			fullKey = key + "[" + k + "]"
		}
		m.parseURLValue(v, vals, fullKey)
	}
}

// parseURLValue always adds values rather than setting them: without an
// index suffix, every element of a slice shares the same key, and setting
// would keep only the last element's values.
func (m Map) parseURLValue(v any, vals url.Values, key string) {
	val := &Value{data: v}
	switch {
	case val.IsObjxMap():
		m.parseURLValues(val.ObjxMap(), vals, key)
	case val.IsObjxMapSlice():
		for i, sv := range val.MustObjxMapSlice() {
			m.parseURLValues(sv, vals, urlValuesSliceElemKey(key, i))
		}
	case val.IsStrSlice(), val.IsBoolSlice(),
		val.IsFloat32Slice(), val.IsFloat64Slice(),
		val.IsIntSlice(), val.IsInt8Slice(), val.IsInt16Slice(), val.IsInt32Slice(), val.IsInt64Slice(),
		val.IsUintSlice(), val.IsUint8Slice(), val.IsUint16Slice(), val.IsUint32Slice(), val.IsUint64Slice():
		for i, sv := range val.StringSlice() {
			vals.Add(urlValuesSliceElemKey(key, i), sv)
		}
	case val.IsInterSlice():
		// Mixed slices, such as JSON arrays, are encoded element by element.
		for i, sv := range val.MustInterSlice() {
			if sv != nil {
				m.parseURLValue(sv, vals, urlValuesSliceElemKey(key, i))
			}
		}
	default:
		vals.Add(key, val.String())
	}
}

// urlValuesSliceElemKey returns the key for the i-th element of the slice
// stored under key, according to the configured slice key suffix.
func urlValuesSliceElemKey(key string, i int) string {
	if urlValuesSliceKeySuffix == URLValuesSliceKeySuffixIndex {
		return key + "[" + strconv.Itoa(i) + "]"
	}
	return key + urlValuesSliceKeySuffix
}

// URLQuery gets an encoded URL query representing the given
// Obj. This function requires that the wrapped object be a
// map[string]any
func (m Map) URLQuery() (string, error) {
	return m.URLValues().Encode(), nil
}
