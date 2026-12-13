// Package value provides a dynamic value type for the template engine.
//
// The value package implements MiniJinja's dynamic type system, which allows
// templates to work with values of different types (strings, numbers, lists,
// maps, etc.) without compile-time type information.
//
// # Core Concepts
//
// The Value type is the central type in this package. It can hold any Go value
// and provides methods for type checking, conversion, and operations. Values
// can be created from Go primitives using constructor functions like FromInt,
// FromString, FromSlice, etc.
//
// # Type System
//
// MiniJinja supports the following value kinds:
//   - Undefined: Represents a missing or undefined value
//   - None: Represents null/nil
//   - Bool: Boolean true/false
//   - Number: Integers and floating-point numbers
//   - String: UTF-8 text strings (safe or unsafe for auto-escaping)
//   - Bytes: Binary data
//   - Seq: Ordered sequences (arrays/slices)
//   - Map: Key-value mappings (dictionaries/objects)
//   - Iterable: Lazy iterators
//   - Callable: Functions and macros
//   - Plain: Custom objects with attribute access
//
// # Example Usage
//
//	// Create values from Go types
//	name := value.FromString("World")
//	count := value.FromInt(42)
//	items := value.FromSlice([]value.Value{
//	    value.FromString("apple"),
//	    value.FromString("banana"),
//	})
//
//	// Create a map/dict value
//	context := value.FromMap(map[string]value.Value{
//	    "name":  name,
//	    "count": count,
//	    "items": items,
//	})
//
//	// Type checking
//	if name.Kind() == value.KindString {
//	    fmt.Println("It's a string!")
//	}
//
// # Maps
//
// There are two kinds of map values.  Go maps with string keys (FromMap,
// and FromAny for maps with string keys and structs) iterate in sorted key
// order.  Maps created by templates ({1: 'a'}, dict(), ...) and FromValueMap
// are a [Map]: an insertion ordered map with [Value] keys where, like in
// Python and MiniJinja for Rust, 1, 1.0 and true are the same key, but 1
// and "1" are not.  Use [Value.AsValueMap] to inspect any map with its
// original keys; [Value.AsMap] converts the keys to strings.
//
//	// Conversion
//	if s, ok := name.AsString(); ok {
//	    fmt.Println("String value:", s)
//	}
package value

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxValueDepth = 128

// ErrRecursiveValue is returned when formatting a value that references itself.
var ErrRecursiveValue = errors.New("cannot format recursive value")

// ErrRecursionLimit is returned when formatting exceeds the maximum container nesting depth.
var ErrRecursionLimit = errors.New("recursion limit exceeded")

type containerID struct {
	typ    reflect.Type
	ptr    uintptr
	length int
}

func containerIdentity(v any) (containerID, bool) {
	if v == nil {
		return containerID{}, false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Chan, reflect.UnsafePointer:
		ptr := rv.Pointer()
		if ptr == 0 {
			return containerID{}, false
		}
		return containerID{typ: rv.Type(), ptr: ptr}, true
	case reflect.Slice:
		if rv.Len() == 0 {
			return containerID{}, false
		}
		return containerID{typ: rv.Type(), ptr: rv.Pointer(), length: rv.Len()}, true
	default:
		return containerID{}, false
	}
}

type formatState struct {
	seen            []containerID
	depth           int
	failOnRecursion bool
}

func (s *formatState) enter(id containerID, hasID bool) error {
	if hasID {
		for _, prev := range s.seen {
			if prev == id {
				return ErrRecursiveValue
			}
		}
	}
	if s.depth >= maxValueDepth {
		return ErrRecursionLimit
	}
	if hasID {
		s.seen = append(s.seen, id)
	}
	s.depth++
	return nil
}

func (s *formatState) leave(hasID bool) {
	s.depth--
	if hasID {
		s.seen = s.seen[:len(s.seen)-1]
	}
}

// Callable is an interface for callable objects like functions and macros.
//
// Types that implement Callable can be invoked from templates using the
// call syntax: {{ my_function(arg1, arg2) }} or {{ my_macro(key=value) }}.
//
// Example implementation:
//
//	type myCallable struct{}
//
//	func (m *myCallable) Call(state State, args []Value, kwargs map[string]Value) (Value, error) {
//	    // Process positional arguments
//	    if len(args) > 0 {
//	        fmt.Println("First arg:", args[0].String())
//	    }
//	    // Process keyword arguments
//	    if name, ok := kwargs["name"]; ok {
//	        fmt.Println("Name:", name.String())
//	    }
//	    return FromString("result"), nil
//	}
type Callable interface {
	// Call invokes the callable with positional and keyword arguments.
	//
	// The state provides access to the template rendering context.
	// The args slice contains positional arguments in order.
	// The kwargs map contains keyword arguments by name.
	//
	// Returns the result value and any error that occurred.
	Call(state State, args []Value, kwargs map[string]Value) (Value, error)
}

// Object is an interface for custom objects with attribute access.
//
// Types that implement Object can expose attributes that can be accessed
// from templates using dot notation: {{ obj.attribute_name }}.
//
// This is useful for exposing Go structs and custom types to templates
// with specific attribute access semantics.
//
// Example implementation:
//
//	type User struct {
//	    Username string
//	    Email    string
//	}
//
//	func (u *User) GetAttr(name string) Value {
//	    switch name {
//	    case "username":
//	        return FromString(u.Username)
//	    case "email":
//	        return FromString(u.Email)
//	    default:
//	        return Undefined()
//	    }
//	}
type Object interface {
	// GetAttr returns the value of the named attribute.
	//
	// If the attribute doesn't exist, returns Undefined().
	GetAttr(name string) Value
}

// MutableObject is an object that supports attribute assignment.
//
// Types that implement MutableObject can have their attributes set from
// templates, typically via {% set obj.attr = value %} syntax.
//
// This is primarily used for special objects like namespace() that need
// to support attribute assignment across scopes.
//
// Example implementation:
//
//	type Namespace struct {
//	    attrs map[string]Value
//	}
//
//	func (n *Namespace) GetAttr(name string) Value {
//	    if v, ok := n.attrs[name]; ok {
//	        return v
//	    }
//	    return Undefined()
//	}
//
//	func (n *Namespace) SetAttr(name string, val Value) {
//	    n.attrs[name] = val
//	}
type MutableObject interface {
	Object
	// SetAttr sets the value of the named attribute.
	SetAttr(name string, val Value)
}

// ValueKind describes the type of a Value.
//
// ValueKind is used to determine what type of data a Value contains without
// needing to perform type assertions. This allows for efficient type checking
// in templates and filters.
//
// Example usage:
//
//	val := FromString("hello")
//	if val.Kind() == KindString {
//	    s, _ := val.AsString()
//	    fmt.Println("String:", s)
//	}
type ValueKind int

const (
	// KindUndefined represents an undefined or missing value.
	//
	// Undefined values are returned when accessing non-existent variables,
	// attributes, or items. In templates, undefined values typically render
	// as empty strings unless strict undefined behavior is enabled.
	KindUndefined ValueKind = iota

	// KindNone represents a null/nil value.
	//
	// None is the equivalent of null in JSON, nil in Go, or None in Python.
	// It's used to explicitly represent the absence of a value.
	KindNone

	// KindBool represents a boolean value (true or false).
	//
	// Boolean values are used in conditionals and logic operations.
	KindBool

	// KindNumber represents a numeric value (integer or floating-point).
	//
	// Numbers can be either int64 or float64 internally, and support
	// arithmetic operations.
	KindNumber

	// KindString represents a text string.
	//
	// Strings can be either safe (pre-escaped) or unsafe (need escaping).
	// Safe strings are marked internally and won't be escaped again by
	// auto-escaping.
	KindString

	// KindBytes represents binary data.
	//
	// Bytes are similar to strings but represent raw binary data rather
	// than UTF-8 text.
	KindBytes

	// KindSeq represents an ordered sequence (array/list).
	//
	// Sequences can be iterated over and indexed by integer position.
	KindSeq

	// KindMap represents a key-value mapping (dict/object).
	//
	// Maps associate keys with values and can be accessed using dot
	// notation or bracket notation in templates.  Maps created with FromMap
	// have string keys, maps created by templates (see [Map]) can have keys
	// of any kind.
	KindMap

	// KindIterable represents a lazy iterator.
	//
	// Iterables are special sequences that are consumed when iterated.
	// They may not have a known length and can only be iterated once.
	KindIterable

	// KindCallable represents a callable object (function/macro).
	//
	// Callables can be invoked with arguments from templates.
	KindCallable

	// KindPlain represents a custom object with attribute access.
	//
	// Plain objects implement the Object interface and expose attributes
	// that can be accessed from templates.
	KindPlain

	// KindInvalid represents an invalid or corrupt value.
	//
	// This is rarely encountered and typically indicates an internal error.
	KindInvalid
)

func (k ValueKind) String() string {
	switch k {
	case KindUndefined:
		return "undefined"
	case KindNone:
		return "none"
	case KindBool:
		return "bool"
	case KindNumber:
		return "number"
	case KindString:
		return "string"
	case KindBytes:
		return "bytes"
	case KindSeq:
		return "sequence"
	case KindMap:
		return "map"
	case KindIterable:
		return "iterator"
	case KindCallable:
		return "callable"
	case KindPlain:
		return "plain object"
	case KindInvalid:
		return "invalid value"
	default:
		return "unknown"
	}
}

// Value represents a dynamically typed value in the template engine.
//
// Value is the core type used throughout MiniJinja for representing template
// data. It can hold any Go value and provides methods for type checking,
// conversion, and operations.
//
// Values are immutable for primitive types (strings, numbers, booleans) but
// sequences and maps are referenced, meaning modifications to the underlying
// Go slice or map will be visible through the Value.
//
// # Creating Values
//
// Values are typically created using constructor functions:
//
//	str := FromString("hello")
//	num := FromInt(42)
//	list := FromSlice([]Value{str, num})
//	dict := FromMap(map[string]Value{"key": str})
//
// Go values can also be automatically converted using FromAny:
//
//	val := FromAny(map[string]interface{}{
//	    "name": "Alice",
//	    "age": 30,
//	})
//
// # Type Checking
//
// Use the Kind() method to check the type:
//
//	if val.Kind() == KindString {
//	    // It's a string
//	}
//
// Or use type-specific checking methods:
//
//	if val.IsUndefined() { /* ... */ }
//	if val.IsTrue() { /* ... */ }
//
// # Type Conversion
//
// Use As* methods to convert to specific types:
//
//	if s, ok := val.AsString(); ok {
//	    fmt.Println("String value:", s)
//	}
//	if i, ok := val.AsInt(); ok {
//	    fmt.Println("Integer value:", i)
//	}
//
// # Operations
//
// Values support various operations defined in ops.go:
//
//	result, err := val1.Add(val2)  // arithmetic
//	cmp, ok := val1.Compare(val2)  // comparison
//	contains := val.Contains(item) // containment
type Value struct {
	data any
}

// internal marker types for special values
type undefinedType struct {
	silent bool
}
type noneType struct{}

var (
	undefinedVal       = undefinedType{}
	silentUndefinedVal = undefinedType{silent: true}
	noneVal            = noneType{}
)

// Undefined returns the undefined value.
//
// Undefined represents a missing or non-existent value. In templates,
// undefined values typically render as empty strings unless strict
// undefined behavior is enabled.
//
// Example usage:
//
//	// Return undefined from a custom object
//	func (obj *MyObject) GetAttr(name string) Value {
//	    if name == "existing" {
//	        return FromString("value")
//	    }
//	    return Undefined()  // attribute doesn't exist
//	}
func Undefined() Value {
	return Value{data: undefinedVal}
}

// SilentUndefined returns an undefined value that does not trigger strict
// undefined errors when rendered or evaluated for truthiness.
//
// This is used internally for expressions like "a if cond" where the
// false branch is omitted.
func SilentUndefined() Value {
	return Value{data: silentUndefinedVal}
}

// None returns the none/null value.
//
// None represents an explicit null value, equivalent to null in JSON,
// nil in Go, or None in Python.
//
// Example usage:
//
//	context := FromMap(map[string]Value{
//	    "name": FromString("Alice"),
//	    "age":  None(),  // explicitly null
//	})
func None() Value {
	return Value{data: noneVal}
}

// True returns the boolean true value.
//
// This is a convenience function equivalent to FromBool(true).
func True() Value {
	return Value{data: true}
}

// False returns the boolean false value.
//
// This is a convenience function equivalent to FromBool(false).
func False() Value {
	return Value{data: false}
}

// FromBool creates a Value from a boolean.
//
// Example usage:
//
//	isActive := FromBool(true)
//	// In template: {% if isActive %}...{% endif %}
func FromBool(v bool) Value {
	return Value{data: v}
}

// FromInt creates a Value from an int64.
//
// Integer values support arithmetic operations and can be compared.
//
// Example usage:
//
//	count := FromInt(42)
//	// In template: {{ count + 1 }}  -> 43
func FromInt(v int64) Value {
	return Value{data: v}
}

// FromFloat creates a Value from a float64.
//
// Floating-point values support arithmetic operations. Special values
// like infinity and NaN are handled according to Go's float64 semantics.
//
// Example usage:
//
//	price := FromFloat(19.99)
//	// In template: {{ price * 1.2 }}  -> 23.988
func FromFloat(v float64) Value {
	return Value{data: v}
}

// FromString creates a Value from a string.
//
// String values are not marked as safe and will be escaped by auto-escaping
// if enabled. For pre-escaped HTML, use FromSafeString instead.
//
// Example usage:
//
//	name := FromString("Alice")
//	// In template: {{ name }}  -> Alice
//	html := FromString("<b>Bold</b>")
//	// In template with escaping: {{ html }}  -> &lt;b&gt;Bold&lt;/b&gt;
func FromString(v string) Value {
	return Value{data: v}
}

// FromSafeString creates a Value from a safe (pre-escaped) string.
//
// Safe strings are marked as already escaped and will not be escaped again
// by auto-escaping. This is useful when you want to include HTML or other
// markup that should be rendered as-is.
//
// Example usage:
//
//	html := FromSafeString("<b>Bold</b>")
//	// In template with escaping: {{ html }}  -> <b>Bold</b>
//
// Use this with caution - ensure the string is actually safe to prevent XSS.
func FromSafeString(v string) Value {
	return Value{data: safeString(v)}
}

// safeString is an internal wrapper for strings that should not be escaped.
type safeString string

// bigIntValue wraps a big.Int for large integer values.
type bigIntValue struct {
	*big.Int
}

// Iterator represents a lazy iterator value.
// Unlike sequences, iterators are consumed when iterated and don't have a length.
type Iterator struct {
	items []Value
	name  string // e.g., "range", "reversed"
}

// NewIterator creates a new iterator from items.
func NewIterator(name string, items []Value) *Iterator {
	return &Iterator{items: items, name: name}
}

// FromIterator creates a Value from an Iterator.
func FromIterator(iter *Iterator) Value {
	return Value{data: iter}
}

// Items returns the iterator's items (consuming it conceptually).
func (i *Iterator) Items() []Value {
	return i.items
}

// FromBigInt creates a Value from a big.Int for arbitrary-precision integers.
//
// Big integers are used when values exceed the range of int64. They support
// the same arithmetic operations as regular integers.
//
// Example usage:
//
//	large := new(big.Int)
//	large.SetString("123456789012345678901234567890", 10)
//	val := FromBigInt(large)
//	// In template: {{ val + 1 }}
func FromBigInt(v *big.Int) Value {
	return Value{data: bigIntValue{v}}
}

// FromBytes creates a Value from a byte slice.
//
// Byte values represent binary data. They can be used for non-text content
// and are distinct from strings (which are UTF-8 text).
//
// Example usage:
//
//	data := FromBytes([]byte{0x48, 0x65, 0x6c, 0x6c, 0x6f})
//	// In template: {{ data }}  -> Hello
func FromBytes(v []byte) Value {
	return Value{data: v}
}

// tupleValue distinguishes Jinja tuples from ordinary list sequences.
// It intentionally remains internal so Go slices continue to convert to lists.
type tupleValue []Value

// FromTuple creates a tuple Value from a slice of Values.
//
// Tuples behave like sequences, but render with parentheses and retain their
// type through tuple-specific sequence operations.
func FromTuple(v []Value) Value {
	return Value{data: tupleValue(v)}
}

// FromSlice creates a Value from a slice of Values.
//
// Slices represent ordered sequences (arrays/lists) that can be iterated
// over and indexed by position. They correspond to arrays in JSON and
// lists in Python.
//
// Example usage:
//
//	items := FromSlice([]Value{
//	    FromString("apple"),
//	    FromString("banana"),
//	    FromString("cherry"),
//	})
//	// In template: {% for item in items %}{{ item }}{% endfor %}
//	// In template: {{ items[0] }}  -> apple
//	// In template: {{ items|length }}  -> 3
func FromSlice(v []Value) Value {
	return Value{data: v}
}

// FromMap creates a Value from a map of string to Value.
//
// Maps represent key-value associations (dictionaries/objects) that can be
// accessed using dot notation or bracket notation in templates. They
// correspond to objects in JSON and dicts in Python.
//
// Example usage:
//
//	user := FromMap(map[string]Value{
//	    "name":  FromString("Alice"),
//	    "age":   FromInt(30),
//	    "email": FromString("alice@example.com"),
//	})
//	// In template: {{ user.name }}  -> Alice
//	// In template: {{ user["age"] }}  -> 30
//	// In template: {% for key in user %}{{ key }}{% endfor %}
//
// Go maps have no order, so the keys are iterated (and rendered) in sorted
// order.  To create a map with keys that are not strings or with a specific
// order, use [FromValueMap].
func FromMap(v map[string]Value) Value {
	return Value{data: v}
}

// FromCallable creates a Value from a Callable.
//
// Callables can be invoked from templates using function call syntax.
// This is useful for exposing custom functions to templates.
//
// Example usage:
//
//	type MyFunc struct{}
//	func (f *MyFunc) Call(args []Value, kwargs map[string]Value) (Value, error) {
//	    return FromString("Hello!"), nil
//	}
//
//	fn := FromCallable(&MyFunc{})
//	context := FromMap(map[string]Value{"greet": fn})
//	// In template: {{ greet() }}  -> Hello!
func FromCallable(c Callable) Value {
	return Value{data: c}
}

// FromObject creates a Value from an Object.
//
// Objects expose attributes that can be accessed from templates using dot
// notation. This is useful for exposing custom types with specific attribute
// access semantics.
//
// Example usage:
//
//	type User struct {
//	    Name string
//	    Age  int
//	}
//
//	func (u *User) GetAttr(name string) Value {
//	    switch name {
//	    case "name": return FromString(u.Name)
//	    case "age": return FromInt(int64(u.Age))
//	    default: return Undefined()
//	    }
//	}
//
//	user := &User{Name: "Alice", Age: 30}
//	val := FromObject(user)
//	// In template: {{ user.name }}  -> Alice
func FromObject(o Object) Value {
	return Value{data: o}
}

// FromAny creates a Value from any Go value using reflection.
//
// FromAny automatically converts Go types to their corresponding Value types:
//   - nil -> None()
//   - bool -> FromBool()
//   - int types -> FromInt()
//   - uint types -> FromInt(), or FromBigInt() above the int64 range
//   - float types -> FromFloat()
//   - json.Number -> FromInt() or FromFloat(), based on its literal; invalid or
//     unrepresentable numbers become Undefined()
//   - string -> FromString()
//   - []byte -> FromBytes()
//   - slices/arrays -> FromSlice() (recursively)
//   - maps with string keys -> FromMap() (recursively)
//   - maps with other keys -> FromValueMap() with the keys converted to
//     values and sorted (recursively)
//   - *Map -> FromValueMap()
//   - structs -> FromMap() (using exported fields and json tags)
//   - pointers/interfaces -> dereference and convert
//
// This is the most convenient way to convert Go data to Values, but it
// uses reflection and may be slower than using specific constructors.
//
// Example usage:
//
//	data := FromAny(map[string]interface{}{
//	    "name": "Alice",
//	    "age":  30,
//	    "tags": []string{"admin", "user"},
//	})
//	// Equivalent to:
//	// FromMap(map[string]Value{
//	//     "name": FromString("Alice"),
//	//     "age": FromInt(30),
//	//     "tags": FromSlice([]Value{
//	//         FromString("admin"),
//	//         FromString("user"),
//	//     }),
//	// })
func FromAny(v any) Value {
	if v == nil {
		return None()
	}

	// Already a Value
	if val, ok := v.(Value); ok {
		return val
	}
	if obj, ok := v.(Object); ok {
		return FromObject(obj)
	}
	if number, ok := v.(json.Number); ok {
		return fromJSONNumber(number)
	}

	rv := reflect.ValueOf(v)
	return fromReflectValue(rv)
}

func fromJSONNumber(number json.Number) Value {
	if !json.Valid([]byte(number.String())) {
		return Undefined()
	}
	if i, err := number.Int64(); err == nil {
		return FromInt(i)
	}
	if f, err := number.Float64(); err == nil {
		return FromFloat(f)
	}
	return Undefined()
}

func fromReflectValue(rv reflect.Value) Value {
	if !rv.IsValid() {
		return None()
	}
	if rv.CanInterface() {
		switch val := rv.Interface().(type) {
		case Value:
			return val
		case json.Number:
			return fromJSONNumber(val)
		case *Map:
			if val == nil {
				return None()
			}
			return FromValueMap(val)
		}
	}

	switch rv.Kind() {
	case reflect.Bool:
		return FromBool(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return FromInt(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if u > math.MaxInt64 {
			return FromBigInt(new(big.Int).SetUint64(u))
		}
		return FromInt(int64(u))
	case reflect.Float32, reflect.Float64:
		return FromFloat(rv.Float())
	case reflect.String:
		return FromString(rv.String())
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return FromBytes(rv.Bytes())
		}
		slice := make([]Value, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			slice[i] = fromReflectValue(rv.Index(i))
		}
		return FromSlice(slice)
	case reflect.Array:
		slice := make([]Value, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			slice[i] = fromReflectValue(rv.Index(i))
		}
		return FromSlice(slice)
	case reflect.Map:
		if rv.Type().Key().Kind() == reflect.String {
			m := make(map[string]Value, rv.Len())
			iter := rv.MapRange()
			for iter.Next() {
				m[iter.Key().String()] = fromReflectValue(iter.Value())
			}
			return FromMap(m)
		}
		// Maps with other keys keep their keys as values, so that a
		// map[int]string can be indexed with integers.  Go maps have no
		// order, so the keys are sorted like MiniJinja for Rust sorts them.
		pairs := make([][2]Value, 0, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			pairs = append(pairs, [2]Value{fromReflectValue(iter.Key()), fromReflectValue(iter.Value())})
		}
		sortPairs(pairs)
		m := newMapWithCapacity(len(pairs))
		for _, pair := range pairs {
			m.Set(pair[0], pair[1])
		}
		return FromValueMap(m)
	case reflect.Struct:
		return fromStruct(rv)
	case reflect.Ptr, reflect.Interface:
		if rv.IsNil() {
			return None()
		}
		return fromReflectValue(rv.Elem())
	default:
		// Wrap unknown types as-is for potential method calls
		return Value{data: rv.Interface()}
	}
}

func fromStruct(rv reflect.Value) Value {
	t := rv.Type()
	m := make(map[string]Value)
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() {
			continue
		}
		name := field.Name
		// Check for json tag
		if tag := field.Tag.Get("json"); tag != "" {
			parts := strings.Split(tag, ",")
			if parts[0] != "" && parts[0] != "-" {
				name = parts[0]
			} else if parts[0] == "-" {
				continue
			}
		}
		m[name] = fromReflectValue(rv.Field(i))
	}
	return FromMap(m)
}

// Kind returns the kind of value.
func (v Value) Kind() ValueKind {
	switch d := v.data.(type) {
	case undefinedType:
		return KindUndefined
	case noneType:
		return KindNone
	case bool:
		return KindBool
	case int64, float64, bigIntValue:
		return KindNumber
	case string, safeString:
		return KindString
	case []byte:
		return KindBytes
	case []Value, tupleValue:
		return KindSeq
	case map[string]Value, *Map:
		return KindMap
	case *Iterator:
		return KindIterable
	case Callable:
		return KindCallable
	case Object:
		// Check ObjectRepr to determine the appropriate kind
		switch GetObjectRepr(d) {
		case ObjectReprSeq:
			return KindSeq
		case ObjectReprMap:
			return KindMap
		case ObjectReprIterable:
			return KindIterable
		default:
			return KindPlain
		}
	default:
		return KindPlain
	}
}

// AsCallable returns the Callable if this value is callable.
// This returns true for both Callable and CallableObject implementations.
func (v Value) AsCallable() (Callable, bool) {
	if c, ok := v.data.(Callable); ok {
		return c, true
	}
	// Also check for CallableObject and wrap it
	if obj, ok := v.data.(Object); ok {
		if co, ok := obj.(CallableObject); ok {
			return &callableObjectWrapper{co}, true
		}
	}
	return nil, false
}

// callableObjectWrapper wraps a CallableObject as a Callable
type callableObjectWrapper struct {
	obj CallableObject
}

func (w *callableObjectWrapper) Call(state State, args []Value, kwargs map[string]Value) (Value, error) {
	return w.obj.ObjectCall(state, args, kwargs)
}

// IsCallable returns true if this value is callable.
func (v Value) IsCallable() bool {
	if _, ok := v.data.(Callable); ok {
		return true
	}
	if obj, ok := v.data.(Object); ok {
		if _, ok := obj.(CallableObject); ok {
			return true
		}
	}
	return false
}

// IsUndefined returns true if the value is undefined.
func (v Value) IsUndefined() bool {
	_, ok := v.data.(undefinedType)
	return ok
}

// IsSilentUndefined returns true if the value is an undefined value that
// should not trigger strict undefined errors.
func (v Value) IsSilentUndefined() bool {
	if u, ok := v.data.(undefinedType); ok {
		return u.silent
	}
	return false
}

// IsNone returns true if the value is none.
func (v Value) IsNone() bool {
	_, ok := v.data.(noneType)
	return ok
}

// IsTrue returns the truthiness of the value.
func (v Value) IsTrue() bool {
	switch d := v.data.(type) {
	case undefinedType, noneType:
		return false
	case bool:
		return d
	case int64:
		return d != 0
	case float64:
		return d != 0 && !math.IsNaN(d)
	case string:
		return d != ""
	case safeString:
		return d != ""
	case []byte:
		return len(d) > 0
	case []Value:
		return len(d) > 0
	case tupleValue:
		return len(d) > 0
	case *Iterator:
		return len(d.items) > 0
	case map[string]Value:
		return len(d) > 0
	case *Map:
		return d.Len() > 0
	case Object:
		return GetObjectTruth(d)
	default:
		return true
	}
}

// String returns a string representation of the value.
func (v Value) String() string {
	s, _ := formatValue(v, false, &formatState{})
	return s
}

// TryString returns a string representation of the value, returning an error
// if a recursive or overly nested container value is encountered.
func (v Value) TryString() (string, error) {
	return formatValue(v, false, &formatState{failOnRecursion: true})
}

// Repr returns a debug representation of the value.
func (v Value) Repr() string {
	s, _ := formatValue(v, true, &formatState{})
	return s
}

// TryRepr returns a debug representation of the value, returning an error if
// a recursive or overly nested container value is encountered.
func (v Value) TryRepr() (string, error) {
	return formatValue(v, true, &formatState{failOnRecursion: true})
}

func formatValue(v Value, repr bool, state *formatState) (string, error) {
	switch d := v.data.(type) {
	case undefinedType:
		if repr {
			return "undefined", nil
		}
		return "", nil
	case noneType:
		return "None", nil
	case bool:
		if d {
			return "True", nil
		}
		return "False", nil
	case int64:
		return strconv.FormatInt(d, 10), nil
	case bigIntValue:
		return d.String(), nil
	case float64:
		return formatFloat(d, repr), nil
	case string:
		if repr {
			return pythonStringRepr(d), nil
		}
		return d, nil
	case safeString:
		if repr {
			return pythonStringRepr(string(d)), nil
		}
		return string(d), nil
	case []byte:
		if repr {
			return fmt.Sprintf("b%q", d), nil
		}
		return string(d), nil
	case []Value:
		if len(d) == 0 {
			return "[]", nil
		}
		id, hasID := containerIdentity(d)
		if err := state.enter(id, hasID); err != nil {
			if state.failOnRecursion {
				return "", err
			}
			return "[...]", nil
		}
		defer state.leave(hasID)
		return formatSequenceWith(d, false, state)
	case tupleValue:
		if len(d) == 0 {
			return "()", nil
		}
		id, hasID := containerIdentity(d)
		if err := state.enter(id, hasID); err != nil {
			if state.failOnRecursion {
				return "", err
			}
			return "(...)", nil
		}
		defer state.leave(hasID)
		return formatSequenceWith([]Value(d), true, state)
	case *Iterator:
		if len(d.items) == 0 {
			return "[]", nil
		}
		id, hasID := containerIdentity(d)
		if err := state.enter(id, hasID); err != nil {
			if state.failOnRecursion {
				return "", err
			}
			return "[...]", nil
		}
		defer state.leave(hasID)
		return formatSequenceWith(d.items, false, state)
	case map[string]Value:
		if len(d) == 0 {
			return "{}", nil
		}
		id, hasID := containerIdentity(d)
		if err := state.enter(id, hasID); err != nil {
			if state.failOnRecursion {
				return "", err
			}
			return "{...}", nil
		}
		defer state.leave(hasID)
		return formatStringMapWith(d, state)
	case *Map:
		if d.Len() == 0 {
			return "{}", nil
		}
		id, hasID := containerIdentity(d)
		if err := state.enter(id, hasID); err != nil {
			if state.failOnRecursion {
				return "", err
			}
			return "{...}", nil
		}
		defer state.leave(hasID)
		return formatMapWith(d, state)
	case Object:
		return formatObject(d, state)
	default:
		return fmt.Sprintf("%v", d), nil
	}
}

func formatObject(obj Object, state *formatState) (string, error) {
	if fmtObj, ok := obj.(ObjectWithFormat); ok {
		id, hasID := containerIdentity(obj)
		if err := state.enter(id, hasID); err != nil {
			if state.failOnRecursion {
				return "", err
			}
			switch GetObjectRepr(obj) {
			case ObjectReprMap:
				return "{...}", nil
			case ObjectReprSeq:
				return "(...)", nil
			case ObjectReprIterable:
				return "[...]", nil
			default:
				return "...", nil
			}
		}
		defer state.leave(hasID)
		return fmtObj.FormatObject(func(child Value) (string, error) {
			return formatValue(child, true, state)
		})
	}
	return fmt.Sprintf("%v", obj), nil
}

// formatFloat formats a float like Rust formats an f64: the shortest
// representation that round-trips, with ".0" added to integral values.
// Display output never uses exponent notation, while debug output (used by
// Repr) switches to it outside of 1e-4 <= |f| < 1e16 like Rust's Debug.
func formatFloat(f float64, debug bool) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	if abs := math.Abs(f); debug && abs != 0 && (abs < 1e-4 || abs >= 1e16) {
		mantissa, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
		n, _ := strconv.Atoi(exp)
		return mantissa + "e" + strconv.Itoa(n)
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// formatStringMapWith formats a Go map with sorted keys.
func formatStringMapWith(m map[string]Value, state *formatState) (string, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		vs, err := formatValue(m[k], true, state)
		if err != nil {
			return "", err
		}
		parts[i] = pythonStringRepr(k) + ": " + vs
	}
	return "{" + strings.Join(parts, ", ") + "}", nil
}

// formatMapWith formats a map in insertion order.
func formatMapWith(m *Map, state *formatState) (string, error) {
	parts := make([]string, m.Len())
	for i, k := range m.keys {
		ks, err := formatValue(k, true, state)
		if err != nil {
			return "", err
		}
		vs, err := formatValue(m.values[i], true, state)
		if err != nil {
			return "", err
		}
		parts[i] = ks + ": " + vs
	}
	return "{" + strings.Join(parts, ", ") + "}", nil
}

func formatSequenceWith(items []Value, tuple bool, state *formatState) (string, error) {
	parts := make([]string, len(items))
	for i, item := range items {
		s, err := formatValue(item, true, state)
		if err != nil {
			return "", err
		}
		parts[i] = s
	}
	if tuple {
		suffix := ""
		if len(items) == 1 {
			suffix = ","
		}
		return "(" + strings.Join(parts, ", ") + suffix + ")", nil
	}
	return "[" + strings.Join(parts, ", ") + "]", nil
}

func pythonStringRepr(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}

	var b strings.Builder
	b.WriteRune(quote)
	for _, ch := range s {
		switch ch {
		case '\'':
			if quote == '\'' {
				b.WriteString("\\'")
			} else {
				b.WriteRune(ch)
			}
		case '"':
			if quote == '"' {
				b.WriteString("\\\"")
			} else {
				b.WriteRune(ch)
			}
		case '\\':
			b.WriteString("\\\\")
		case '\n':
			b.WriteString("\\n")
		case '\r':
			b.WriteString("\\r")
		case '\t':
			b.WriteString("\\t")
		default:
			if ch < 0x20 || ch == 0x7f || (ch >= 0x80 && ch <= 0x9f) {
				fmt.Fprintf(&b, "\\x%02x", ch)
			} else {
				b.WriteRune(ch)
			}
		}
	}
	b.WriteRune(quote)
	return b.String()
}

// IsSafe returns true if this is a safe string.
func (v Value) IsSafe() bool {
	_, ok := v.data.(safeString)
	return ok
}

// IsActualInt returns true if the value is stored as an integer (not a float).
// This distinguishes 42 from 42.0.
func (v Value) IsActualInt() bool {
	_, ok := v.data.(int64)
	return ok
}

// IsActualFloat returns true if the value is stored as a float64.
func (v Value) IsActualFloat() bool {
	_, ok := v.data.(float64)
	return ok
}

// SameAs checks if two values are identical (stricter than equality).
// For objects and sequences/maps, checks if they are the same instance.
// For primitives, checks type match and value equality.
func (v Value) SameAs(other Value) bool {
	// Check if either is an object
	if obj1, ok1 := v.AsObject(); ok1 {
		if obj2, ok2 := other.AsObject(); ok2 {
			// Both are objects - check if same instance
			return obj1 == obj2
		}
		return false
	}
	if _, ok := other.AsObject(); ok {
		return false
	}

	// For sequences and maps, check pointer identity.
	// Two different slice/map literals are never "same as" each other.
	if v.Kind() == KindSeq || v.Kind() == KindMap {
		// In Go, slice identity is determined by the full slice header.
		// Compare pointer, length, and capacity to ensure reslices don't match.
		if s1, ok1 := v.AsSlice(); ok1 {
			if s2, ok2 := other.AsSlice(); ok2 && v.IsTuple() == other.IsTuple() {
				return reflect.ValueOf(s1).Pointer() == reflect.ValueOf(s2).Pointer() &&
					len(s1) == len(s2) &&
					cap(s1) == cap(s2)
			}
		}
		if m1, ok1 := v.data.(map[string]Value); ok1 {
			if m2, ok2 := other.data.(map[string]Value); ok2 {
				return reflect.ValueOf(m1).Pointer() == reflect.ValueOf(m2).Pointer()
			}
		}
		if m1, ok1 := v.data.(*Map); ok1 {
			if m2, ok2 := other.data.(*Map); ok2 {
				return m1 == m2
			}
		}
		return false
	}

	// For primitives - check kind and int/float distinction
	if v.Kind() != other.Kind() {
		return false
	}
	if v.IsActualInt() != other.IsActualInt() {
		return false
	}
	return v.Equal(other)
}

// AsString returns the string value if it is one.
func (v Value) AsString() (string, bool) {
	switch d := v.data.(type) {
	case string:
		return d, true
	case safeString:
		return string(d), true
	default:
		return "", false
	}
}

// AsInt returns the integer value if it is one.
func (v Value) AsInt() (int64, bool) {
	switch d := v.data.(type) {
	case int64:
		return d, true
	case float64:
		// Floats outside of the int64 range have no int64 value; converting
		// them gives an implementation-defined result.
		if d == math.Trunc(d) && d >= math.MinInt64 && d < math.MaxInt64 {
			return int64(d), true
		}
		return 0, false
	default:
		return 0, false
	}
}

// AsFloat returns the float value if it is numeric.
func (v Value) AsFloat() (float64, bool) {
	switch d := v.data.(type) {
	case int64:
		return float64(d), true
	case float64:
		return d, true
	default:
		return 0, false
	}
}

// AsBool returns the boolean value if it is one.
func (v Value) AsBool() (bool, bool) {
	if b, ok := v.data.(bool); ok {
		return b, true
	}
	return false, false
}

// IsTuple returns true if the value is a tuple.
func (v Value) IsTuple() bool {
	_, ok := v.data.(tupleValue)
	return ok
}

// AsSlice returns the sequence's values if it is a list or tuple.
func (v Value) AsSlice() ([]Value, bool) {
	switch s := v.data.(type) {
	case []Value:
		return s, true
	case tupleValue:
		return []Value(s), true
	default:
		return nil, false
	}
}

// AsMap returns the map with string keys if it is one.
//
// For maps created with FromMap this is the map itself.  Maps with [Value]
// keys (such as maps created by templates, see [Map]) are converted into a
// new Go map: keys that are not strings are converted to their string
// representation, so {1: 'a'} becomes map[string]Value{"1": "a"}.  As the
// conversion loses the key types and their order and changes to the
// returned map are not reflected in the value, prefer [Value.AsValueMap] to
// inspect arbitrary maps.
func (v Value) AsMap() (map[string]Value, bool) {
	switch d := v.data.(type) {
	case map[string]Value:
		return d, true
	case *Map:
		return d.stringMap(), true
	case MapGetter:
		return d.Map(), true
	}
	return nil, false
}

// AsValueMap returns the map with [Value] keys if it is one.
//
// For maps created by templates or with FromValueMap this is the map itself
// with its keys in insertion order.  Go maps with string keys (FromMap) and
// objects that implement [MapGetter] are converted into a new [Map] with
// sorted keys, so changes to it are not reflected in the value.
func (v Value) AsValueMap() (*Map, bool) {
	switch d := v.data.(type) {
	case *Map:
		return d, true
	case map[string]Value:
		return mapFromStringMap(d), true
	case MapGetter:
		return mapFromStringMap(d.Map()), true
	}
	return nil, false
}

// Len returns the length of the value if it has one.
func (v Value) Len() (int, bool) {
	switch d := v.data.(type) {
	case string:
		return utf8.RuneCountInString(d), true
	case safeString:
		return utf8.RuneCountInString(string(d)), true
	case []byte:
		return len(d), true
	case []Value:
		return len(d), true
	case tupleValue:
		return len(d), true
	case *Iterator:
		return len(d.items), true
	case map[string]Value:
		return len(d), true
	case *Map:
		return d.Len(), true
	case LenGetter:
		return d.Len()
	case Object:
		if length := GetObjectLen(d); length >= 0 {
			return length, true
		}
		return 0, false
	default:
		return 0, false
	}
}

// GetItem gets an item by key (string or integer index).
func (v Value) GetItem(key Value) Value {
	switch d := v.data.(type) {
	case []Value:
		if idx, ok := sequenceIndex(len(d), key); ok {
			return d[idx]
		}
	case tupleValue:
		if idx, ok := sequenceIndex(len(d), key); ok {
			return d[idx]
		}
	case *Iterator:
		if idx, ok := key.AsInt(); ok {
			if idx < 0 {
				idx = int64(len(d.items)) + idx
			}
			if idx >= 0 && idx < int64(len(d.items)) {
				return d.items[idx]
			}
		}
	case map[string]Value:
		if s, ok := key.AsString(); ok {
			if val, exists := d[s]; exists {
				return val
			}
		}
	case *Map:
		if val, exists := d.Get(key); exists {
			return val
		}
	case string:
		if idx, ok := key.AsInt(); ok {
			return stringCharAt(d, idx)
		}
	case safeString:
		if idx, ok := key.AsInt(); ok {
			return stringCharAt(string(d), idx)
		}
	case ItemGetter:
		// Like get_value in Rust, objects resolve string keys as attributes
		// if their item lookup doesn't know the key.
		if rv := d.GetItem(key); !rv.IsUndefined() {
			return rv
		}
		if obj, ok := d.(Object); ok {
			if s, ok := key.AsString(); ok {
				return obj.GetAttr(s)
			}
		}
		return Undefined()
	case Object:
		// Check for SeqObject for index access
		if idx, ok := key.AsInt(); ok {
			if so, ok := d.(SeqObject); ok {
				length := so.SeqLen()
				if idx < 0 {
					idx = int64(length) + idx
				}
				if idx >= 0 && idx < int64(length) {
					return so.SeqItem(int(idx))
				}
				return Undefined()
			}
		}
		// Fall through to attribute access for string keys
		if s, ok := key.AsString(); ok {
			return d.GetAttr(s)
		}
		return Undefined()
	}
	return Undefined()
}

// stringCharAt returns the character at an index of a string without
// converting the whole string into runes.
func stringCharAt(s string, idx int64) Value {
	if idx < 0 {
		idx = int64(utf8.RuneCountInString(s)) + idx
	}
	if idx < 0 {
		return Undefined()
	}
	var i int64
	for _, r := range s {
		if i == idx {
			return FromString(string(r))
		}
		i++
	}
	return Undefined()
}

func sequenceIndex(length int, key Value) (int64, bool) {
	idx, ok := key.AsInt()
	if !ok {
		return 0, false
	}
	if idx < 0 {
		idx = int64(length) + idx
	}
	return idx, idx >= 0 && idx < int64(length)
}

// GetAttr gets an attribute by name.
func (v Value) GetAttr(name string) Value {
	switch d := v.data.(type) {
	case map[string]Value:
		if val, ok := d[name]; ok {
			return val
		}
	case *Map:
		if val, ok := d.getString(name); ok {
			return val
		}
	case Object:
		return d.GetAttr(name)
	}
	return Undefined()
}

// AsObject returns the Object if this value wraps one.
func (v Value) AsObject() (Object, bool) {
	if o, ok := v.data.(Object); ok {
		return o, true
	}
	return nil, false
}

// AsMutableObject returns the MutableObject if this value wraps one.
func (v Value) AsMutableObject() (MutableObject, bool) {
	if o, ok := v.data.(MutableObject); ok {
		return o, true
	}
	return nil, false
}

// Iterable is an interface for objects that can be iterated.
type Iterable interface {
	Iter() []Value
}

// LenGetter is an interface for objects that have a length.
type LenGetter interface {
	Len() (int, bool)
}

// ItemGetter is an interface for objects that support item access.
type ItemGetter interface {
	GetItem(key Value) Value
}

// MapGetter is an interface for objects that expose mapping data.
type MapGetter interface {
	Map() map[string]Value
}

// Iter returns the value's items. A nil result indicates that the value is not
// iterable; an empty iterable returns a non-nil, empty slice.
func (v Value) Iter() []Value {
	var items []Value

	switch d := v.data.(type) {
	case []Value:
		items = d
	case tupleValue:
		items = []Value(d)
	case *Iterator:
		items = d.items
	case map[string]Value:
		keys := make([]string, 0, len(d))
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		items = make([]Value, len(keys))
		for i, k := range keys {
			items[i] = FromString(k)
		}
	case *Map:
		items = d.Keys()
	case string:
		runes := []rune(d)
		items = make([]Value, len(runes))
		for i, r := range runes {
			items[i] = FromString(string(r))
		}
	case safeString:
		runes := []rune(d)
		items = make([]Value, len(runes))
		for i, r := range runes {
			items[i] = FromString(string(r))
		}
	case Iterable:
		items = d.Iter()
	case Object:
		seq := IterateObject(d)
		if seq == nil {
			return nil
		}
		for item := range seq {
			items = append(items, item)
		}
	default:
		return nil
	}

	if items == nil {
		return []Value{}
	}
	return items
}

// Clone creates a copy of the value.
func (v Value) Clone() Value {
	switch d := v.data.(type) {
	case []Value:
		newSlice := make([]Value, len(d))
		copy(newSlice, d)
		return Value{data: newSlice}
	case tupleValue:
		newTuple := make(tupleValue, len(d))
		copy(newTuple, d)
		return Value{data: newTuple}
	case map[string]Value:
		newMap := make(map[string]Value, len(d))
		for k, val := range d {
			newMap[k] = val
		}
		return Value{data: newMap}
	case *Map:
		return Value{data: d.Clone()}
	default:
		return v // Immutable types can be shared
	}
}

// Raw returns the underlying Go value.
func (v Value) Raw() any {
	return v.data
}
