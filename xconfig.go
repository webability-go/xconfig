// Copyright Philippe Thomassigny 2004-2026.
// Use of this source code is governed by a MIT licence.
// license that can be found in the LICENSE file.

// Package xconfig provides a thread-safe, ordered configuration manager that
// reads and writes .conf files in a structured key=value format.
//
// It extends the classic INI-file concept with automatic type inference,
// multi-value arrays, nested sub-configurations via dotted key notation, and
// full compatibility with the [xcore.XDatasetDef] interface for use in
// templates, database adapters, and other xcore-aware components.
//
// # Installation
//
//	go get -u github.com/webability-go/xconfig
//
// # Quick start
//
//	xc := xconfig.New()
//
//	if err := xc.LoadFile("app.conf"); err != nil {
//	    log.Fatal(err)
//	}
//
//	host, _ := xc.GetString("host")
//	port, _ := xc.GetInt("port")
//	debug, _ := xc.GetBool("debug")
//
//	xc.Set("build", "1.2.3")
//
//	if err := xc.SaveFile("app.conf"); err != nil {
//	    log.Fatal(err)
//	}
//
// # File format
//
// Configuration files are UTF-8 plain text. Lines beginning with # or ; are
// treated as comments and are preserved verbatim during serialisation. Blank
// lines are also preserved. All other lines must follow one of the three
// assignment forms:
//
//	key=value           # normal assignment
//	key:=value          # force-replace — overwrites even when merging
//	key+=value          # force-add    — appends even when loading
//
// Keys are case-sensitive and must not contain the '=' character. Leading and
// trailing whitespace around both the key and the value is trimmed
// automatically. A line with an empty key (=value) is kept as a comment. A key
// with an empty dotted segment (such as .a or a..b) or a segment starting with
// '#' or ';' is an error. Lines starting with # or ; after leading spaces are
// comments too.
//
// A complete example file:
//
//	# app.conf
//	; semicolons are also comments
//
//	host=db.example.com
//	port=5432
//	debug=false
//
//	# repeated keys become arrays
//	tag=stable
//	tag=v2
//
//	# dotted keys create nested sub-configurations
//	cache.host=redis.example.com
//	cache.port=6379
//	cache.ttl=300
//
//	# per-entry operator overrides
//	host:=override.example.com   # always replaces, even in MergeFile
//	tag+=canary                  # always appends,  even in LoadFile
//
// # Type inference
//
// The parser infers the stored Go type from the raw value string:
//
//	Value in file              Stored Go type   Stored value
//	─────────────────────────  ───────────────  ────────────
//	true  / on  / yes         bool             true
//	false / off / no / none   bool             false
//	42, -7, 1000000           int              (integer)
//	3.14, -0.5, 1.5e-3        float64          (float)
//	anything else             string           (as-is)
//
// Because the parser tries bool → int → float → string in that order, values
// such as "1" become int, and "1.0" become float64. Use the forced-string
// prefix described below if you need to store such values as strings.
//
// Only finite decimal numbers become float64: words such as nan, inf or
// infinity (in any case) and hexadecimal floats are strings. The boolean
// keywords are case-sensitive: TRUE or Yes are strings.
//
// # Forced-string prefix
//
// Prefixing a value with a double-quote character (") forces string storage
// regardless of the value content, and the prefix itself is stripped:
//
//	count="123          # stores the string  "123"  (not int 123)
//	flag="true          # stores the string  "true" (not bool true)
//	ratio="1.0          # stores the string  "1.0"  (not float 1.0)
//	empty="             # stores the string  ""
//
// To store a string whose first character is itself a double-quote, use two
// consecutive double-quote characters as the prefix:
//
//	label=""+quoted     # stores the string  `"+quoted`
//
// [Marshal] and [XConfig.SaveFile] restore these prefixes automatically, so a
// save-then-load cycle is always lossless.
//
// # Multi-value parameters (arrays)
//
// Repeating a key on successive lines promotes the stored value from a scalar
// to a typed slice. Values are appended in the order they appear in the file:
//
//	country=MX
//	country=US
//	country=FR
//	# → country  []string{"MX", "US", "FR"}
//
//	port=8080
//	port=8081
//	port=8082
//	# → port  []int{8080, 8081, 8082}
//
//	ratio=0.25
//	ratio=0.75
//	# → ratio  []float64{0.25, 0.75}
//
//	flag=true
//	flag=false
//	# → flag  []bool{true, false}
//
// All values for a given key must be of the same inferred type. Mixing types
// (e.g. an int followed by a bool for the same key) returns an error.
//
// # Nested sub-configurations
//
// A dot in a key name creates a hierarchy. Each segment names a sub-XConfig:
//
//	database.host=db.example.com
//	database.port=5432
//	database.tls=true
//	# → "database" is a *XConfig containing host, port, tls
//
// Nesting can be arbitrarily deep:
//
//	app.cache.redis.host=cache.example.com
//	app.cache.redis.port=6379
//	app.cache.redis.ttl=60
//
// Sub-configurations are accessed via [XConfig.GetConfig]:
//
//	db := xc.GetConfig("database")
//	if db != nil {
//	    host, _ := db.GetString("host")
//	    port, _ := db.GetInt("port")
//	}
//
// Dotted keys can also be used programmatically. [XConfig.Set] and [XConfig.Add]
// accept dotted paths and create the necessary sub-XConfig hierarchy, and every
// getter and [XConfig.Del] resolve dotted paths too:
//
//	xc.Set("database.host", "db.example.com")
//	xc.Set("database.port", 5432)
//	port, _ := xc.GetInt("database.port")   // 5432
//	xc.Del("database.port")
//
// A key cannot hold a plain value and a sub-configuration at the same time:
// "a=5" followed by "a.b=1" (or the reverse) in the same file is an error.
//
// # Assignment operators
//
// The three assignment operators control how a value combines with any existing
// entry that already has the same key, both within a single file and across
// multiple Load/Merge calls:
//
//	=   default — behaviour depends on the Load* or Merge* function used:
//	              Load* replaces existing entries; Merge* appends to them.
//
//	:=  force-replace — always overwrites the current value, regardless of
//	                    whether the caller used a Load* or Merge* function.
//	                    When := appears later in the same file than a plain =
//	                    for the same key, it replaces whatever was built up
//	                    before it in that file.
//
//	+=  force-add — always appends to the current value, regardless of
//	                whether the caller used a Load* or Merge* function.
//	                Useful for unconditionally extending an array defined
//	                in a base file.
//
// Examples of operator interactions:
//
//	# defaults.conf
//	host=primary.example.com
//	tag=stable
//
//	# local.conf  (loaded with MergeFile)
//	host:=override.example.com   # replaces host even in merge mode
//	tag+=canary                  # appends canary even in merge mode
//	# result: host="override.example.com", tag=[]string{"stable","canary"}
//
// # Loading and merging
//
// XConfig provides three families of source loaders, each with a Load variant
// (replaces existing entries) and a Merge variant (appends to existing entries):
//
//	Source      Load           Merge
//	──────────  ─────────────  ──────────────
//	File        LoadFile       MergeFile
//	String      LoadString     MergeString
//	*XConfig    LoadXConfig    MergeXConfig
//
// A common pattern for layered configuration (defaults, environment, local
// overrides):
//
//	xc := xconfig.New()
//	xc.LoadFile("config/defaults.conf")          // base values
//	xc.MergeFile("config/production.conf")       // environment overrides
//	xc.MergeFile("config/local.conf")            // developer-local tweaks
//	// Missing files are silently ignored if you wrap with os.IsNotExist.
//
// When a Load* or Merge* call is made into a non-empty XConfig, the Multiple
// field is set to true, indicating that the data originates from more than one
// source. The entries of the new source are integrated in their own order, and
// its comments are kept, so Marshal and SaveFile produce the same output every
// time. A sub-configuration present in both sources is integrated leaf by leaf:
// loading "database.port=5433" replaces database.port and keeps database.host.
//
// Load* and Merge* return the first error found (with its line number), for
// instance a value whose type cannot be combined with the existing one. The
// configuration may then be partially loaded.
//
// LoadXConfig and MergeXConfig work on a deep copy of their source: the
// destination never shares memory with it, and a config can be merged into
// itself.
//
// # Getting values
//
// The raw value stored for a key is retrieved with [XConfig.Get], which returns
// (interface{}, bool). The concrete type of the interface is one of: string,
// int, float64, bool, []string, []int, []float64, []bool, time.Time,
// []time.Time, or *XConfig.
//
// Type-specific getters perform automatic cross-type conversions:
//
//	Getter              Returns     Converts from
//	──────────────────  ──────────  ───────────────────────────────────
//	GetString(key)      string      any type via fmt.Sprint
//	GetInt(key)         int         float64 (truncated), bool (0 or 1)
//	GetFloat(key)       float64     int (widened), bool (0.0 or 1.0)
//	GetBool(key)        bool        int (!=0), float64 (!=0)
//	GetTime(key)        time.Time   no conversion; must be exact type
//	GetConfig(key)      *XConfig    no conversion; must be exact type
//	GetDataset(key)     XDatasetDef same as GetConfig
//
// Collection getters return typed slices and wrap single scalars in a
// one-element slice, so callers can always range over the result:
//
//	GetStringCollection(key)  →  []string
//	GetIntCollection(key)     →  []int
//	GetFloatCollection(key)   →  []float64
//	GetBoolCollection(key)    →  []bool
//	GetTimeCollection(key)    →  []time.Time
//
// All getters return (zero-value, false) when the key does not exist. They
// accept dotted paths, and the arrays they return are copies: modifying them
// does not modify the configuration.
//
// # Setting and deleting values
//
// [XConfig.Set] creates or replaces the entry for a key. It accepts string,
// int, float64, and bool values, and supports dotted paths:
//
//	xc.Set("host", "localhost")
//	xc.Set("port", 5432)
//	xc.Set("tls", true)
//	xc.Set("database.host", "db.example.com")   // dotted path
//
// [XConfig.Add] appends a value to a key, building a slice on the first
// repeated call. It accepts the same types as Set:
//
//	xc.Add("tag", "stable")
//	xc.Add("tag", "v2")
//	// tag is now []string{"stable", "v2"}
//
// [XConfig.Del] removes a key entirely, including from the insertion order
// so that subsequent serialisation does not include it:
//
//	xc.Del("temp")
//
// Set and Add refuse what could not be written back to a .conf file and read
// again unchanged: invalid keys (empty, empty dotted segment, containing '=' or a
// line break, a segment starting with '#' or ';', ending with ':' or '+'),
// strings containing a line break, and floats that are not finite numbers.
// Add returns the error; Set, whose signature is fixed by xcore.XDatasetDef,
// writes it to the standard log. In both cases the configuration is unchanged.
//
// # Serialisation
//
// [XConfig.Marshal] returns the full configuration as a string in the .conf
// file format. It preserves comments, blank lines, and insertion order.
// String values that would be misinterpreted on reload are automatically
// protected with the " prefix, making the round-trip lossless:
//
//	xc.Set("label", "true")          // stored as string
//	text := xc.Marshal()             // produces:  label="true
//	xc2 := xconfig.New()
//	xc2.LoadString(text)
//	v, _ := xc2.GetString("label")   // "true"  ← string, not bool
//
// Floats are always written with a decimal point (ratio=1.0, not ratio=1), so
// they are read back as float64.
//
// [XConfig.SaveFile] writes the same output to a file with mode 0644.
//
// [XConfig.String] returns a compact, human-readable debug dump (not suitable
// for reloading); its format is XConfig[\nkey:value\n...\n].
//
// # Cloning
//
// [XConfig.Clone] returns a fully independent deep copy of the XConfig. All
// nested sub-configurations and all array slices are recursively cloned, so
// modifications to the clone do not affect the original and vice versa:
//
//	snapshot := xc.Clone().(*xconfig.XConfig)
//	snapshot.Set("env", "test")
//	// xc is unchanged
//
// # Thread safety
//
// All public methods are safe for concurrent use from multiple goroutines.
// Read operations (Get*, Clone, Marshal, String) acquire a shared read lock.
// Write operations (Load*, Merge*, Set, Add, Del, SaveFile) acquire an
// exclusive write lock.
//
// Every sub-XConfig has its own lock. Operations through the parent (dotted
// paths, Load*, Merge*, Marshal, Clone) lock each level from the top down, so
// the *XConfig returned by [XConfig.GetConfig] can also be used concurrently.
//
// The exported fields (Parameters, Comments, Order, Multiple) are not protected:
// use the methods when the XConfig is shared between goroutines.
//
// # File paths
//
// [XConfig.LoadFile], [XConfig.MergeFile], and [XConfig.SaveFile] use the
// filename as it is, including relative paths to parent directories (..):
// configuration files are local and trusted. If a filename is ever built from
// external input, validating it is the caller's responsibility.
package xconfig

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/webability-go/xcore/v2"
)

// VERSION is the semantic version of the XConfig library.
const VERSION = "0.5.2"

// Parameter is an internal storage unit for a single configuration entry.
//
// It pairs a typed value with the type code inferred by the parser and the
// assignment operator recorded from the source file. The type code determines
// how subsequent Add or Merge operations combine this entry with new values.
//
// Type codes:
//
//	0  = unset (zero value; not yet assigned) or a value of an unsupported type set with Set
//	1  = string       11 = []string
//	2  = int          12 = []int
//	3  = float64      13 = []float64
//	4  = bool         14 = []bool
//	21 = *XConfig (nested sub-configuration)
//
// Assignment codes:
//
//	0  = default (follows the Load*/Merge* call semantics)
//	1  = force-replace (:= operator — always overwrites)
//	2  = force-add     (+= operator — always appends)
type Parameter struct {
	paramtype  int
	Value      interface{}
	assignment int
}

func newParam() *Parameter {
	return &Parameter{0, nil, 0}
}

func (p *Parameter) set(paramtype int, value interface{}, assignment int) {
	p.paramtype = paramtype
	p.Value = value
	p.assignment = assignment
}

// add merges a new value into the parameter, promoting scalars to slices when
// the same key appears more than once.
//
// When a scalar (type 1–4) receives a second value of the same scalar type,
// both values are combined into a two-element slice (type 11–14), with the
// existing value first so that insertion order is preserved.
//
// When a scalar receives a slice of the same element type, the existing scalar
// is prepended to the incoming slice.
//
// When a slice (type 11–14) receives a compatible value, the new element or
// elements are appended to the end of the slice.
//
// Passing incompatible types (e.g. adding a bool to an int parameter, or any
// value to a sub-configuration) returns a descriptive error; no mutation occurs.
// Sub-configurations are combined by XConfig.parsemap, never by add.
func (p *Parameter) add(paramtype int, value interface{}, assignment int) error {
	switch p.paramtype {
	case 0: // not set yet — first assignment
		if p.Value != nil {
			return fmt.Errorf("The parameter cannot add a value to a value of unsupported type %T", p.Value)
		}
		p.paramtype = paramtype
		p.Value = value
	case 1: // string
		if paramtype == 1 {
			sub := make([]string, 0, 2)
			p.Value = append(sub, p.Value.(string), value.(string))
			p.paramtype = 11
		} else if paramtype == 11 {
			// Existing scalar goes first to maintain chronological order.
			p.Value = append([]string{p.Value.(string)}, value.([]string)...)
			p.paramtype = 11
		} else {
			return errors.New("The parameter cannot add an incompatible value to a string")
		}
	case 2: // integer
		if paramtype == 2 {
			sub := make([]int, 0, 2)
			p.Value = append(sub, p.Value.(int), value.(int))
			p.paramtype = 12
		} else if paramtype == 12 {
			p.Value = append([]int{p.Value.(int)}, value.([]int)...)
			p.paramtype = 12
		} else {
			return errors.New("The parameter cannot add an incompatible value to an integer")
		}
	case 3: // float64
		if paramtype == 3 {
			sub := make([]float64, 0, 2)
			p.Value = append(sub, p.Value.(float64), value.(float64))
			p.paramtype = 13
		} else if paramtype == 13 {
			p.Value = append([]float64{p.Value.(float64)}, value.([]float64)...)
			p.paramtype = 13
		} else {
			return errors.New("The parameter cannot add an incompatible value to a float")
		}
	case 4: // boolean
		if paramtype == 4 {
			sub := make([]bool, 0, 2)
			p.Value = append(sub, p.Value.(bool), value.(bool))
			p.paramtype = 14
		} else if paramtype == 14 {
			p.Value = append([]bool{p.Value.(bool)}, value.([]bool)...)
			p.paramtype = 14
		} else {
			return errors.New("The parameter cannot add an incompatible value to a boolean")
		}
	case 11: // array of string
		if paramtype == 1 {
			p.Value = append(p.Value.([]string), value.(string))
		} else if paramtype == 11 {
			p.Value = append(p.Value.([]string), value.([]string)...)
		} else {
			return errors.New("The parameter cannot add an incompatible value to an array of strings")
		}
	case 12: // array of int
		if paramtype == 2 {
			p.Value = append(p.Value.([]int), value.(int))
		} else if paramtype == 12 {
			p.Value = append(p.Value.([]int), value.([]int)...)
		} else {
			return errors.New("The parameter cannot add an incompatible value to an array of integers")
		}
	case 13: // array of float64
		if paramtype == 3 {
			p.Value = append(p.Value.([]float64), value.(float64))
		} else if paramtype == 13 {
			p.Value = append(p.Value.([]float64), value.([]float64)...)
		} else {
			return errors.New("The parameter cannot add an incompatible value to an array of floats")
		}
	case 14: // array of bool
		if paramtype == 4 {
			p.Value = append(p.Value.([]bool), value.(bool))
		} else if paramtype == 14 {
			p.Value = append(p.Value.([]bool), value.([]bool)...)
		} else {
			return errors.New("The parameter cannot add an incompatible value to an array of booleans")
		}
	case 21: // nested sub-XConfig: a value cannot be added to it
		return errors.New("The parameter cannot add a value to a sub-configuration")
	default:
		return errors.New("Unknown parameter type")
	}
	return nil
}

// copyValue returns v with a freshly allocated copy of its backing array when
// v is one of the slice types an XConfig stores, so that the result never
// shares storage with v. Any other value is returned as it is.
func copyValue(v interface{}) interface{} {
	switch s := v.(type) {
	case []string:
		dst := make([]string, len(s))
		copy(dst, s)
		return dst
	case []int:
		dst := make([]int, len(s))
		copy(dst, s)
		return dst
	case []float64:
		dst := make([]float64, len(s))
		copy(dst, s)
		return dst
	case []bool:
		dst := make([]bool, len(s))
		copy(dst, s)
		return dst
	case []time.Time:
		dst := make([]time.Time, len(s))
		copy(dst, s)
		return dst
	}
	return v
}

// Clone returns a fully independent deep copy of the Parameter.
//
// Slice backing arrays ([]string, []int, []float64, []bool, []time.Time) are
// copied into freshly allocated slices so that the original and the clone never
// share underlying storage. Nested *XConfig values are cloned recursively via
// their own Clone method.
func (p *Parameter) Clone() *Parameter {
	cloned := newParam()
	clonedval := copyValue(p.Value)
	if cloneable, ok := clonedval.(interface{ Clone() xcore.XDatasetDef }); ok {
		clonedval = cloneable.Clone()
	}
	cloned.set(p.paramtype, clonedval, p.assignment)
	return cloned
}

// XConfigDef is the interface satisfied by XConfig. It extends
// xcore.XDatasetDef with no additional methods, providing a named type alias
// that callers can use to accept any XConfig-compatible value.
type XConfigDef interface {
	xcore.XDatasetDef
}

// XConfig is a thread-safe, ordered key-value configuration store.
//
// Parameters maps each key to its typed Parameter value.
// Comments maps sentinel keys of the form "#<n>" to the corresponding comment
// or blank line text, preserving them across serialisation round-trips.
// Order records the insertion sequence of both parameters and comments, which
// is reproduced faithfully by Marshal and SaveFile.
// Multiple is set to true the first time a second source is loaded or merged
// into this config, indicating that the data originates from more than one
// file or string.
//
// New is the recommended constructor, but the zero value XConfig{} is also
// ready for use (its maps are created on the first write).
//
// The exported fields are read and written without any lock: use the methods
// when the XConfig is shared between goroutines.
type XConfig struct {
	Parameters map[string]Parameter
	Comments   map[string]string
	Order      []string
	Multiple   bool
	mutex      sync.RWMutex
}

// New creates and returns an empty XConfig ready for use.
//
//	xc := xconfig.New()
//	xc.Set("host", "localhost")
//	xc.Set("port", 5432)
func New() *XConfig {
	return &XConfig{
		Parameters: make(map[string]Parameter),
		Comments:   make(map[string]string),
		Multiple:   false,
	}
}

// ── Private helpers ───────────────────────────────────────────────────────────

// mInit creates the maps of a zero-value XConfig. It must be called with the
// write lock held (or on an XConfig private to the caller) before any write.
func (c *XConfig) mInit() {
	if c.Parameters == nil {
		c.Parameters = make(map[string]Parameter)
	}
	if c.Comments == nil {
		c.Comments = make(map[string]string)
	}
}

// errorAt builds an xconfig error, prefixed with the line number of the source
// file or string when it is known (line > 0).
func errorAt(line int, format string, args ...interface{}) error {
	msg := fmt.Sprintf(format, args...)
	if line > 0 {
		return fmt.Errorf("xconfig: line %d: %s", line, msg)
	}
	return errors.New("xconfig: " + msg)
}

// splitKey splits a dotted key into its first segment and the remainder.
// nested is false when key has no dot.
func splitKey(key string) (first, rest string, nested bool) {
	pos := strings.Index(key, ".")
	if pos < 0 {
		return strings.TrimSpace(key), "", false
	}
	return strings.TrimSpace(key[:pos]), strings.TrimSpace(key[pos+1:]), true
}

// validateKey reports whether key can be stored and written back to a .conf
// file without changing its meaning on reload. A key must not be empty, must
// not contain '=' or line breaks, must not end with ':' or '+' (they would be
// read back as the := and += operators), and every dotted segment must be
// non-empty and must not start with '#' or ';' (comment marks).
func validateKey(key string) error {
	k := strings.TrimSpace(key)
	if k == "" {
		return errors.New("key must not be empty")
	}
	if strings.ContainsAny(k, "=\n\r") {
		return fmt.Errorf("key %q must not contain '=' or line breaks", key)
	}
	if last := k[len(k)-1]; last == ':' || last == '+' {
		return fmt.Errorf("key %q must not end with ':' or '+' (assignment operators)", key)
	}
	for _, seg := range strings.Split(k, ".") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			return fmt.Errorf("key %q has an empty segment", key)
		}
		if seg[0] == '#' || seg[0] == ';' {
			return fmt.Errorf("key %q: a segment must not start with '#' or ';' (comment marks)", key)
		}
	}
	return nil
}

// validateValue reports whether value can be written to a .conf file and read
// back unchanged: strings must not contain line breaks (they would become new
// lines, i.e. new entries, in the file) and floats must be finite numbers.
func validateValue(value interface{}) error {
	switch v := value.(type) {
	case string:
		if strings.ContainsAny(v, "\n\r") {
			return errors.New("string values must not contain line breaks")
		}
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("float value %v cannot be stored, only finite numbers are supported", v)
		}
	}
	return nil
}

// isDecimalNumber reports whether s is made only of the characters of a
// decimal number (digits, sign, decimal point, exponent). It keeps words such
// as "nan", "inf" or "infinity" and hexadecimal floats out of the float type.
func isDecimalNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789+-.eE", r) {
			return false
		}
	}
	return true
}

// inferValue applies the type inference of the parser to a raw (trimmed) value
// string and returns the typed value with its type code:
// a leading '"' forces a string (the '"' is removed); yes/true/on and
// no/none/false/off are bools; integers are ints; finite decimal numbers are
// float64; anything else is a string.
func inferValue(strvalue string) (interface{}, int) {
	if len(strvalue) > 0 && strvalue[0] == '"' {
		return strvalue[1:], 1
	}
	switch strvalue {
	case "yes", "true", "on":
		return true, 4
	case "no", "none", "false", "off":
		return false, 4
	}
	if intvalue, err := strconv.Atoi(strvalue); err == nil {
		return intvalue, 2
	}
	if isDecimalNumber(strvalue) {
		if floatvalue, err := strconv.ParseFloat(strvalue, 64); err == nil && !math.IsInf(floatvalue, 0) {
			return floatvalue, 3
		}
	}
	return strvalue, 1
}

// needsQuotePrefix reports whether the string s would be misinterpreted on
// reload — that is, whether the parser would infer a type other than string
// for it, or would strip its leading '"'. When this function returns true,
// Marshal and SaveFile prepend a '"' character so that a subsequent LoadFile or
// LoadString call restores the original string without data loss.
func needsQuotePrefix(s string) bool {
	if len(s) > 0 && s[0] == '"' {
		return true
	}
	_, paramtype := inferValue(s)
	return paramtype != 1
}

// formatFloat writes a float64 so that the parser reads it back as a float64:
// the shortest exact representation, with ".0" added when it would otherwise
// look like an integer (1.0 is written "1.0", not "1").
func formatFloat(v float64) string {
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}

func (c *XConfig) addcomment(line int, comment string) error {
	c.mInit()
	id := "#" + strconv.Itoa(line)
	if _, used := c.Comments[id]; used {
		c.appendComment(comment)
		return nil
	}
	c.Comments[id] = comment
	c.Order = append(c.Order, id)
	return nil
}

// appendComment adds a comment (or blank line) at the end of the Order with a
// sentinel id that is not used yet. It is used when the comments of a second
// source are integrated, since their own line numbers may collide.
func (c *XConfig) appendComment(comment string) {
	c.mInit()
	n := len(c.Order) + 1
	id := "#" + strconv.Itoa(n)
	for {
		if _, used := c.Comments[id]; !used {
			break
		}
		n++
		id = "#" + strconv.Itoa(n)
	}
	c.Comments[id] = comment
	c.Order = append(c.Order, id)
}

// subconfig returns the sub-XConfig stored under key (a single segment). When
// the key does not exist and create is true, an empty sub-XConfig is created.
// It is an error when key already holds a value that is not a sub-configuration.
// The caller must hold c's write lock (or own c privately).
func (c *XConfig) subconfig(line int, key string, create bool) (*XConfig, error) {
	if p, ok := c.Parameters[key]; ok {
		if sub, ok := p.Value.(*XConfig); ok && sub != nil {
			return sub, nil
		}
		return nil, errorAt(line, "key %q holds a %T value, it cannot be used as a sub-configuration", key, p.Value)
	}
	if !create {
		return nil, nil
	}
	sub := New()
	c.Parameters[key] = Parameter{paramtype: 21, Value: sub}
	c.Order = append(c.Order, key)
	return sub, nil
}

// addparam adds value to the entry for key (dotted paths allowed), building an
// array when the key already holds a compatible value. Each sub-XConfig on the
// path is write-locked while it is modified (top-down, after its parent).
func (c *XConfig) addparam(line int, key string, typeparam int, value interface{}, assignment int) error {
	c.mInit()
	first, rest, nested := splitKey(key)
	if nested {
		sub, err := c.subconfig(line, first, true)
		if err != nil {
			return err
		}
		sub.mutex.Lock()
		defer sub.mutex.Unlock()
		return sub.addparam(line, rest, typeparam, value, assignment)
	}

	p, ok := c.Parameters[first]
	if !ok {
		c.Parameters[first] = Parameter{paramtype: typeparam, Value: value, assignment: assignment}
		c.Order = append(c.Order, first)
		return nil
	}
	if err := p.add(typeparam, value, assignment); err != nil {
		return errorAt(line, "key %q: %v", first, err)
	}
	p.assignment = assignment // preserve operator code for parsemap routing
	c.Parameters[first] = p
	return nil
}

// setparam replaces (or creates) the entry for key with the given typed value.
// When key contains a dot, the first segment names a sub-XConfig and the
// remainder is resolved recursively, creating intermediate sub-configs as
// needed. This allows callers such as Set("db.host", "localhost") to build the
// correct nested hierarchy instead of creating a literal "db.host" flat entry.
// Each sub-XConfig on the path is write-locked while it is modified.
func (c *XConfig) setparam(line int, key string, typeparam int, value interface{}, assignment int) error {
	c.mInit()
	first, rest, nested := splitKey(key)
	if nested {
		sub, err := c.subconfig(line, first, true)
		if err != nil {
			return err
		}
		sub.mutex.Lock()
		defer sub.mutex.Unlock()
		return sub.setparam(line, rest, typeparam, value, assignment)
	}

	if _, ok := c.Parameters[first]; !ok {
		c.Order = append(c.Order, first)
	}
	c.Parameters[first] = Parameter{paramtype: typeparam, Value: value, assignment: assignment}
	return nil
}

// parseline parses a single line from a configuration file or string into
// tempConfig, applying type inference and operator detection.
//
// The operator is read from the characters just before the first '=' of the
// line, so key names are never corrupted and an operator inside the value is
// never detected: "host:=db.example.com" yields key="host", assignment=1
// (force-replace); "url=http://host:=path" is a normal assignment of the value
// "http://host:=path"; "a+=b:=c" adds the value "b:=c" to a.
//
// Empty lines, lines starting with # or ; (after optional spaces) and lines
// without '=' are kept as comments. An invalid key (see validateKey) is an error.
func (c *XConfig) parseline(line int, data string) error {
	trimmed := strings.TrimLeft(data, " \t")
	if len(trimmed) == 0 || trimmed[0] == '#' || trimmed[0] == ';' {
		return c.addcomment(line, data)
	}

	posequal := strings.Index(data, "=")
	if posequal < 0 {
		return c.addcomment(line, data) // no '=' found → treat as comment
	}

	keypart := data[:posequal]
	assignment := 0
	if strings.HasSuffix(keypart, ":") {
		assignment = 1 // force replace
		keypart = keypart[:len(keypart)-1]
	} else if strings.HasSuffix(keypart, "+") {
		assignment = 2 // force add
		keypart = keypart[:len(keypart)-1]
	}

	key := strings.TrimSpace(keypart)
	if len(key) == 0 {
		return c.addcomment(line, data)
	}
	if err := validateKey(key); err != nil {
		return errorAt(line, "%v", err)
	}

	value, typeparam := inferValue(strings.TrimSpace(data[posequal+1:]))

	// := (force-replace) must call setparam so that a later entry in the same
	// file/string overwrites any earlier value accumulated in tempConfig.
	// += (force-add) and plain = both accumulate via addparam.
	if assignment == 1 {
		return c.setparam(line, key, typeparam, value, assignment)
	}
	return c.addparam(line, key, typeparam, value, assignment)
}

// parsemap integrates all entries from data into c.
//
// data must be private to the caller (a temporary parse result or a clone):
// its maps and values are moved into c, not copied.
//
// When c is empty (first load), c takes the content of data as it is.
//
// When c already contains entries (subsequent load or merge), the entries of
// data are integrated in data's order (so the result is deterministic), and
// data's comments are appended in their place. Each parameter is routed through
// either setparam (replace semantics) or addparam (append semantics); the
// routing respects per-entry assignment operators (:= and +=) that were
// recorded during parsing, overriding the global merge flag where necessary.
// Sub-configurations present on both sides are integrated leaf by leaf.
//
// The first error stops the integration and is returned.
func (c *XConfig) parsemap(data *XConfig, merge bool) error {
	c.mInit()
	if len(c.Parameters) == 0 && len(c.Order) == 0 {
		if data.Parameters != nil {
			c.Parameters = data.Parameters
		}
		if data.Comments != nil {
			c.Comments = data.Comments
		}
		c.Order = data.Order
		return nil
	}

	for _, key := range data.Order {
		if len(key) == 0 {
			continue
		}
		if key[0] == '#' {
			c.appendComment(data.Comments[key])
			continue
		}
		v, ok := data.Parameters[key]
		if !ok {
			continue // key listed in Order without a parameter: nothing to integrate
		}
		if err := c.integrate(key, v, merge); err != nil {
			return err
		}
	}
	c.Multiple = true
	return nil
}

// integrate puts the parameter v of a private source under key in c, following
// the Load (replace) or Merge (add) semantics and the per-entry operators.
func (c *XConfig) integrate(key string, v Parameter, merge bool) error {
	if newsub, ok := v.Value.(*XConfig); ok {
		if existing, exists := c.Parameters[key]; exists {
			if sub, ok := existing.Value.(*XConfig); ok && sub != nil {
				// Both sides are sub-configurations: integrate leaf by leaf, so a
				// Load of "db.port" replaces db.port and keeps db.host.
				sub.mutex.Lock()
				defer sub.mutex.Unlock()
				if err := sub.parsemap(newsub, merge); err != nil {
					return fmt.Errorf("xconfig: in sub-configuration %q: %w", key, err)
				}
				return nil
			}
			if merge {
				return errorAt(0, "key %q holds a %T value, a sub-configuration cannot be merged into it", key, existing.Value)
			}
		}
		return c.setparam(0, key, 21, newsub, 0)
	}

	if v.assignment == 1 || (v.assignment == 0 && !merge) {
		return c.setparam(0, key, v.paramtype, v.Value, v.assignment)
	}
	return c.addparam(0, key, v.paramtype, v.Value, v.assignment)
}

// loadandparse opens filename, reads it line by line, and integrates its
// entries into c according to merge. The path is used as it is (see LoadFile).
func (c *XConfig) loadandparse(filename string, merge bool) error {
	if len(filename) == 0 {
		return nil
	}
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	tempConfig := New()
	scanner := bufio.NewScanner(file)
	ln := 1
	for scanner.Scan() {
		if err := tempConfig.parseline(ln, scanner.Text()); err != nil {
			return fmt.Errorf("%w (file %s)", err, filename)
		}
		ln++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return c.parsemap(tempConfig, merge)
}

func (c *XConfig) parsestring(data string, merge bool) error {
	if len(data) == 0 {
		return nil
	}
	tempConfig := New()
	scanner := bufio.NewScanner(strings.NewReader(data))
	line := 1
	for scanner.Scan() {
		if err := tempConfig.parseline(line, scanner.Text()); err != nil {
			return err
		}
		line++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return c.parsemap(tempConfig, merge)
}

// ── String representation ─────────────────────────────────────────────────────

// String returns a human-readable ordered summary of the XConfig contents.
// Comments and blank lines are included verbatim; parameter entries are
// rendered as "key:value". This output is intended for debugging and logging;
// use Marshal or SaveFile to produce a configuration text that can be reloaded.
//
//	xc := xconfig.New()
//	xc.Set("host", "localhost")
//	xc.Set("port", 5432)
//	fmt.Print(xc)
//	// Output:
//	// XConfig[
//	// host:localhost
//	// port:5432
//	// ]
func (c *XConfig) String() string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	sdata := []string{}
	for _, val := range c.Order {
		if len(val) == 0 {
			continue // guard against empty sentinel keys
		}
		if val[0] == '#' {
			sdata = append(sdata, c.Comments[val])
		} else {
			sdata = append(sdata, val+":"+fmt.Sprint(c.Parameters[val].Value))
		}
	}
	return "XConfig[\n" + strings.Join(sdata, "\n") + "\n]\n"
}

// GoString returns the same content as String, prefixed with "#". It is
// invoked by the %#v formatting verb and by Go's default struct printer.
func (c *XConfig) GoString() string {
	return "#" + c.String()
}

// ── Public API — write operations ────────────────────────────────────────────

// Set creates or replaces the entry for key with value.
//
// Accepted value types are string, int, float64, and bool. Values of any
// other type are stored with type code 0 and serialised via fmt.Sprint.
//
// Dotted key paths create or update nested sub-configurations:
//
//	xc.Set("host", "db.example.com")
//	xc.Set("port", 5432)
//	xc.Set("tls", true)
//	xc.Set("timeout", 30.5)
//
//	// Dotted path — creates or updates a "database" sub-config:
//	xc.Set("database.host", "db.example.com")
//	xc.Set("database.port", 5432)
//
//	db := xc.GetConfig("database")
//	// db.GetString("host") → "db.example.com"
//	// db.GetInt("port")    → 5432
//
// Set cannot return an error (its signature is fixed by xcore.XDatasetDef), so
// when the key or the value cannot be stored, the error is written to the
// standard log and the configuration is not modified. This happens when the key
// is invalid (empty, empty dotted segment, containing '=' or a line break,
// starting with '#' or ';', ending with ':' or '+'), when a string value
// contains a line break, when a float is not a finite number, or when a dotted
// path goes through a key that holds a plain value.
//
// The stored entry has the default assignment, so when this XConfig is later
// used as the source of MergeXConfig its values are added, not forced.
func (c *XConfig) Set(key string, value interface{}) {
	if err := validateKey(key); err != nil {
		log.Printf("xconfig.XConfig.Set: %v (value ignored)", err)
		return
	}
	if err := validateValue(value); err != nil {
		log.Printf("xconfig.XConfig.Set: key %q: %v (value ignored)", key, err)
		return
	}
	var valuetype int
	switch value.(type) {
	case string:
		valuetype = 1
	case int:
		valuetype = 2
	case float64:
		valuetype = 3
	case bool:
		valuetype = 4
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if err := c.setparam(0, key, valuetype, value, 0); err != nil {
		log.Printf("xconfig.XConfig.Set: %v (value ignored)", err)
	}
}

// Add appends value to the entry for key, building a typed slice when the key
// already holds a scalar value of the same type.
//
// Accepted value types are string, int, float64, and bool. Passing a value of
// any other type returns an error. Appending a value whose type is incompatible
// with the existing entry (e.g. adding a bool to an int key) also returns an
// error; the configuration is not modified in that case.
//
//	xc.Add("country", "MX")
//	xc.Add("country", "US")
//	xc.Add("country", "FR")
//	countries, _ := xc.GetStringCollection("country")
//	// countries == []string{"MX", "US", "FR"}
//
//	xc.Add("port", 8080)
//	xc.Add("port", 8081)
//	ports, _ := xc.GetIntCollection("port")
//	// ports == []int{8080, 8081}
//
// Add accepts dotted paths like Set. It returns a non-nil error, and does not
// modify the configuration, when the key is invalid (see Set), when a string
// value contains a line break or a float is not a finite number.
func (c *XConfig) Add(key string, value interface{}) error {
	if err := validateKey(key); err != nil {
		return fmt.Errorf("xconfig: %w", err)
	}
	if err := validateValue(value); err != nil {
		return fmt.Errorf("xconfig: key %q: %w", key, err)
	}
	var valuetype int
	switch value.(type) {
	case string:
		valuetype = 1
	case int:
		valuetype = 2
	case float64:
		valuetype = 3
	case bool:
		valuetype = 4
	default:
		return errors.New("The XConfig.Add function only accepts string, integer, float64 and boolean values")
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.addparam(0, key, valuetype, value, 0)
}

// Del removes the entry for key from the configuration. If the key does not
// exist, Del is a no-op. The key is removed from Parameters, Comments, and
// Order, so subsequent calls to Marshal, SaveFile, String, and iteration via
// Order will not include it.
//
// Dotted paths remove an entry of a sub-configuration (the sub-configuration
// itself is kept, even when it becomes empty):
//
//	xc.Set("temp", "scratch")
//	xc.Del("temp")
//	_, exists := xc.Get("temp")  // exists == false
//
//	xc.Del("database.port")      // removes port from the "database" sub-config
func (c *XConfig) Del(key string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.delparam(key)
}

// delparam is Del without locking c; each sub-XConfig on a dotted path is
// write-locked while its entry is removed.
func (c *XConfig) delparam(key string) {
	_, isParam := c.Parameters[key]
	_, isComment := c.Comments[key]
	if !isParam && !isComment {
		first, rest, nested := splitKey(key)
		if nested {
			if p, ok := c.Parameters[first]; ok {
				if sub, ok := p.Value.(*XConfig); ok && sub != nil {
					sub.mutex.Lock()
					sub.delparam(rest)
					sub.mutex.Unlock()
				}
			}
		}
		return
	}

	delete(c.Parameters, key)
	delete(c.Comments, key)

	// Build a new slice instead of modifying Order in-place during iteration.
	newOrder := c.Order[:0]
	for _, v := range c.Order {
		if v != key {
			newOrder = append(newOrder, v)
		}
	}
	c.Order = newOrder
}

// ── Public API — read operations ─────────────────────────────────────────────

// lookup returns the value stored under key, read-locking c. A key that does
// not exist literally is resolved as a dotted path through the sub-XConfigs,
// each one read-locked in turn (top-down, after its parent). Slice values are
// returned as copies, so the caller can never modify the stored data without
// going through the locks.
func (c *XConfig) lookup(key string) (interface{}, bool) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	if p, ok := c.Parameters[key]; ok {
		return copyValue(p.Value), true
	}
	first, rest, nested := splitKey(key)
	if !nested {
		return nil, false
	}
	if p, ok := c.Parameters[first]; ok {
		if sub, ok := p.Value.(*XConfig); ok && sub != nil {
			return sub.lookup(rest)
		}
	}
	return nil, false
}

// Get returns the raw value stored under key and a boolean indicating whether
// the key was found. The concrete type of the returned interface{} is one of:
// string, int, float64, bool, []string, []int, []float64, []bool, or *XConfig.
// Arrays are returned as copies. key can be a dotted path (database.port).
//
// Returns (nil, false) when the key does not exist.
//
//	if v, ok := xc.Get("port"); ok {
//	    fmt.Println(v)        // e.g. 5432 (int)
//	    fmt.Printf("%T\n", v) // "int"
//	}
func (c *XConfig) Get(key string) (interface{}, bool) {
	if value, ok := c.lookup(key); ok {
		return value, true
	}
	return nil, false
}

// GetDataset returns the value of key as an xcore.XDatasetDef. Only nested
// sub-XConfig entries satisfy this interface. Returns (nil, false) when the
// key does not exist or holds a scalar value.
//
//	// Config file:
//	//   database.host=localhost
//	//   database.port=5432
//
//	if ds, ok := xc.GetDataset("database"); ok {
//	    // ds implements xcore.XDatasetDef and can be passed to xcore templates.
//	    host, _ := ds.GetString("host")  // "localhost"
//	}
func (c *XConfig) GetDataset(key string) (xcore.XDatasetDef, bool) {
	if value, ok := c.lookup(key); ok {
		if xc, ok := value.(*XConfig); ok {
			return xc, true
		}
	}
	return nil, false
}

// GetCollection returns the value of key as an xcore.XDatasetCollectionDef.
// Returns (nil, false) when the key does not exist or its value does not
// implement that interface.
func (c *XConfig) GetCollection(key string) (xcore.XDatasetCollectionDef, bool) {
	if value, ok := c.lookup(key); ok {
		if col, ok := value.(xcore.XDatasetCollectionDef); ok {
			return col, true
		}
	}
	return nil, false
}

// GetString returns the value of key as a string. If the stored value is not
// already a string, it is converted with fmt.Sprint. Returns ("", false) when
// the key does not exist.
//
//	xc.Set("version", "2.3.1")
//	ver, ok := xc.GetString("version")   // "2.3.1", true
//
//	xc.Set("port", 8080)
//	port, ok := xc.GetString("port")     // "8080", true (int → string)
func (c *XConfig) GetString(key string) (string, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case string:
			return v, true
		default:
			return fmt.Sprint(v), true
		}
	}
	return "", false
}

// GetInt returns the value of key as an int. Float64 values are truncated
// toward zero; bool values are converted to 1 (true) or 0 (false). Returns
// (0, false) when the key does not exist or the value cannot be converted.
//
//	xc.Set("workers", 4)
//	n, ok := xc.GetInt("workers")   // 4, true
//
//	xc.Set("ratio", 1.9)
//	r, ok := xc.GetInt("ratio")     // 1, true (float64 truncated toward zero)
//
//	xc.Set("enabled", true)
//	e, ok := xc.GetInt("enabled")   // 1, true (bool → int)
func (c *XConfig) GetInt(key string) (int, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case int:
			return v, true
		case float64:
			return int(v), true
		case bool:
			if v {
				return 1, true
			}
			return 0, true
		}
	}
	return 0, false
}

// GetFloat returns the value of key as a float64. Int values are widened
// without loss; bool values are converted to 1.0 (true) or 0.0 (false).
// Returns (0, false) when the key does not exist or the value cannot be
// converted.
//
//	xc.Set("ratio", 3.14)
//	r, ok := xc.GetFloat("ratio")   // 3.14, true
//
//	xc.Set("count", 7)
//	n, ok := xc.GetFloat("count")   // 7.0,  true (int widened)
func (c *XConfig) GetFloat(key string) (float64, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case float64:
			return v, true
		case int:
			return float64(v), true
		case bool:
			if v {
				return 1.0, true
			}
			return 0.0, true
		}
	}
	return 0, false
}

// GetBool returns the value of key as a bool. Non-zero int and float64 values
// are true; zero values are false. Returns (false, false) when the key does
// not exist or the value cannot be converted.
//
//	xc.Set("debug", true)
//	d, ok := xc.GetBool("debug")    // true,  true
//
//	xc.Set("retries", 0)
//	r, ok := xc.GetBool("retries")  // false, true (zero int → false)
//
//	xc.Set("factor", 2.5)
//	f, ok := xc.GetBool("factor")   // true,  true (non-zero float → true)
func (c *XConfig) GetBool(key string) (bool, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case bool:
			return v, true
		case int:
			return v != 0, true
		case float64:
			return v != 0, true
		}
	}
	return false, false
}

// GetTime returns the value of key as a time.Time. Returns (time.Time{}, false)
// when the key does not exist or its value is not a time.Time.
//
// Note: the parser does not parse dates from configuration files; time.Time
// values can only be stored programmatically via Set.
//
//	deadline := time.Now().Add(24 * time.Hour)
//	xc.Set("deadline", deadline)
//	t, ok := xc.GetTime("deadline")  // deadline, true
func (c *XConfig) GetTime(key string) (time.Time, bool) {
	if value, ok := c.lookup(key); ok {
		if t, ok := value.(time.Time); ok {
			return t, true
		}
	}
	return time.Time{}, false
}

// GetStringCollection returns the value of key as a []string slice. A single
// string scalar is wrapped in a one-element slice so that callers can always
// range over the result without a type switch. Returns (nil, false) when the
// key does not exist or holds an incompatible type.
//
//	// Config file:
//	//   tag=stable
//	//   tag=canary
//	tags, ok := xc.GetStringCollection("tag")
//	// tags == []string{"stable", "canary"}, ok == true
//
//	// Single-value promotion:
//	xc.Set("env", "production")
//	envs, ok := xc.GetStringCollection("env")
//	// envs == []string{"production"}, ok == true
func (c *XConfig) GetStringCollection(key string) ([]string, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case []string:
			return v, true
		case string:
			return []string{v}, true
		}
	}
	return nil, false
}

// GetBoolCollection returns the value of key as a []bool slice. A single bool
// scalar is wrapped in a one-element slice. Returns (nil, false) when the key
// does not exist or holds an incompatible type.
//
//	// Config file:
//	//   flag=true
//	//   flag=false
//	//   flag=true
//	flags, ok := xc.GetBoolCollection("flag")
//	// flags == []bool{true, false, true}, ok == true
func (c *XConfig) GetBoolCollection(key string) ([]bool, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case []bool:
			return v, true
		case bool:
			return []bool{v}, true
		}
	}
	return nil, false
}

// GetIntCollection returns the value of key as a []int slice. A single int
// scalar is wrapped in a one-element slice. Returns (nil, false) when the key
// does not exist or holds an incompatible type.
//
//	// Config file:
//	//   port=8080
//	//   port=8081
//	//   port=8082
//	ports, ok := xc.GetIntCollection("port")
//	// ports == []int{8080, 8081, 8082}, ok == true
func (c *XConfig) GetIntCollection(key string) ([]int, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case []int:
			return v, true
		case int:
			return []int{v}, true
		}
	}
	return nil, false
}

// GetFloatCollection returns the value of key as a []float64 slice. A single
// float64 scalar is wrapped in a one-element slice. Returns (nil, false) when
// the key does not exist or holds an incompatible type.
//
//	// Config file:
//	//   ratio=0.25
//	//   ratio=0.50
//	//   ratio=0.75
//	ratios, ok := xc.GetFloatCollection("ratio")
//	// ratios == []float64{0.25, 0.50, 0.75}, ok == true
func (c *XConfig) GetFloatCollection(key string) ([]float64, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case []float64:
			return v, true
		case float64:
			return []float64{v}, true
		}
	}
	return nil, false
}

// GetTimeCollection returns the value of key as a []time.Time slice. A single
// time.Time value is wrapped in a one-element slice. Returns (nil, false) when
// the key does not exist or holds an incompatible type.
func (c *XConfig) GetTimeCollection(key string) ([]time.Time, bool) {
	if value, ok := c.lookup(key); ok {
		switch v := value.(type) {
		case []time.Time:
			return v, true
		case time.Time:
			return []time.Time{v}, true
		}
	}
	return nil, false
}

// Clone returns a fully independent deep copy of the XConfig as an
// xcore.XDatasetDef. All nested sub-configurations and all array slices are
// recursively cloned; modifying the clone does not affect the original, and
// modifying the original does not affect the clone.
//
// The returned value can be type-asserted to *XConfig when a concrete type is
// needed:
//
//	snapshot := original.Clone().(*xconfig.XConfig)
//	snapshot.Set("env", "test")
//	// original remains unchanged
func (c *XConfig) Clone() xcore.XDatasetDef {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	cloned := New()
	for id, val := range c.Parameters {
		cloned.Parameters[id] = *(&val).Clone()
	}
	for id, val := range c.Comments {
		cloned.Comments[id] = val
	}
	cloned.Order = make([]string, len(c.Order))
	copy(cloned.Order, c.Order)
	cloned.Multiple = c.Multiple
	return cloned
}

// GetConfig returns the nested sub-XConfig stored under key, or nil when the
// key does not exist or its value is not a *XConfig.
//
//	// Config file:
//	//   database.host=db.example.com
//	//   database.port=5432
//	//   database.tls=true
//
//	db := xc.GetConfig("database")
//	if db != nil {
//	    host, _ := db.GetString("host")  // "db.example.com"
//	    port, _ := db.GetInt("port")     // 5432
//	    tls,  _ := db.GetBool("tls")     // true
//	}
func (c *XConfig) GetConfig(key string) *XConfig {
	if value, ok := c.lookup(key); ok {
		if xc, ok := value.(*XConfig); ok {
			return xc
		}
	}
	return nil
}

// ── Load / Merge ──────────────────────────────────────────────────────────────

// LoadFile reads the file at filename and populates the XConfig, replacing any
// existing entry that shares a key with one from the file. Entries that exist
// in the config but are absent from the file are left untouched.
//
// To add entries from the file without replacing existing ones, use MergeFile.
//
//	xc := xconfig.New()
//	if err := xc.LoadFile("/etc/myapp/app.conf"); err != nil {
//	    log.Fatal(err)
//	}
//	host, _ := xc.GetString("host")
//	port, _ := xc.GetInt("port")
//
// The filename is used as it is (relative paths to parent directories are
// accepted). LoadFile returns an error if the file cannot be opened, if any line
// cannot be parsed (the error gives the line number), or if a value cannot be
// combined with the existing one.
func (c *XConfig) LoadFile(filename string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.loadandparse(filename, false)
}

// MergeFile reads the file at filename and merges its entries into the XConfig.
// When a key already exists, the new value is appended to form an array;
// existing entries are not replaced. To replace existing entries instead, use
// LoadFile.
//
//	xc := xconfig.New()
//	xc.LoadFile("defaults.conf")
//	xc.MergeFile("local.conf")   // extends or supplements defaults
//
//	// Per-entry operators still take effect inside a merge:
//	// "host:=override.example.com" in local.conf will always replace host.
//
// The filename is used as it is. MergeFile returns an error if the file cannot
// be opened, if any line cannot be parsed (the error gives the line number), or
// if a value cannot be combined with the existing one.
func (c *XConfig) MergeFile(filename string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.loadandparse(filename, true)
}

// LoadString parses the configuration text in data and replaces any existing
// entries that share a key with entries from data. The format is identical to
// a configuration file. Use MergeString to add entries without replacing
// existing ones.
//
//	xc := xconfig.New()
//	xc.LoadString("host=localhost\nport=5432\ndebug=false\n")
//	host, _ := xc.GetString("host")   // "localhost"
//	port, _ := xc.GetInt("port")      // 5432
//	debug, _ := xc.GetBool("debug")   // false
func (c *XConfig) LoadString(data string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.parsestring(data, false)
}

// MergeString parses the configuration text in data and merges its entries
// into the XConfig. Existing entries are extended rather than replaced.
//
//	xc := xconfig.New()
//	xc.LoadString("tag=stable\n")
//	xc.MergeString("tag=latest\n")
//	tags, _ := xc.GetStringCollection("tag")
//	// tags == []string{"stable", "latest"}
func (c *XConfig) MergeString(data string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.parsestring(data, true)
}

// LoadXConfig copies all entries from src into c, replacing existing entries.
// src is deep-cloned before insertion, so subsequent modifications to either
// object do not affect the other. Use MergeXConfig to add entries without
// replacing existing ones.
//
// LoadXConfig is a no-op when src is nil.
//
//	base := xconfig.New()
//	base.LoadFile("base.conf")
//
//	active := xconfig.New()
//	active.LoadXConfig(base)         // independent copy of base
//	active.Set("env", "production")  // does not affect base
func (c *XConfig) LoadXConfig(data *XConfig) error {
	if data == nil {
		return nil
	}
	// Deep copy taken under data's read lock, before locking c: c never shares
	// memory with data, and c.LoadXConfig(c) does not deadlock.
	src := data.Clone().(*XConfig)
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.parsemap(src, false)
}

// MergeXConfig merges all entries from src into c. Existing entries are
// extended rather than replaced; src is not modified.
//
// MergeXConfig is a no-op when src is nil.
//
//	defaults := xconfig.New()
//	defaults.LoadFile("defaults.conf")
//
//	xc := xconfig.New()
//	xc.LoadFile("app.conf")
//	xc.MergeXConfig(defaults)   // fills in any keys absent from app.conf
func (c *XConfig) MergeXConfig(data *XConfig) error {
	if data == nil {
		return nil
	}
	// Deep copy taken under data's read lock, before locking c: c never shares
	// memory with data, and c.MergeXConfig(c) does not deadlock.
	src := data.Clone().(*XConfig)
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.parsemap(src, true)
}

// ── Serialisation ─────────────────────────────────────────────────────────────

// buildLevel serialises the XConfig at the given key prefix, recursing into
// nested sub-configurations. String values that would be misinterpreted by the
// parser on reload (boolean keywords, numeric literals, strings starting with
// '"') are written with a leading '"' character to preserve their type.
// Empty sentinel keys in Order are skipped to prevent index-out-of-range panics.
// Floats are always written with a decimal point (1.0, not 1) so that they are
// read back as float64. Each sub-XConfig is read-locked while it is written;
// an empty sub-XConfig writes nothing (not even an empty line).
func (c *XConfig) buildLevel(prefix string) string {
	sdata := []string{}
	for _, val := range c.Order {
		if len(val) == 0 {
			continue // skip empty sentinel keys
		}
		if val[0] == '#' {
			sdata = append(sdata, c.Comments[val])
		} else {
			param, ok := c.Parameters[val]
			if !ok {
				continue // key listed in Order without a parameter: nothing to write
			}
			switch param.paramtype {
			case 3: // float64 — always with a decimal point
				sdata = append(sdata, prefix+val+"="+formatFloat(param.Value.(float64)))
			case 1: // string — protect ambiguous values with a leading '"'
				strval := param.Value.(string)
				if needsQuotePrefix(strval) {
					sdata = append(sdata, prefix+val+"=\""+strval)
				} else {
					sdata = append(sdata, prefix+val+"="+strval)
				}
			case 11: // []string — protect each element individually
				for _, v := range param.Value.([]string) {
					if needsQuotePrefix(v) {
						sdata = append(sdata, prefix+val+"=\""+v)
					} else {
						sdata = append(sdata, prefix+val+"="+v)
					}
				}
			case 12: // []int
				for _, v := range param.Value.([]int) {
					sdata = append(sdata, prefix+val+"="+strconv.Itoa(v))
				}
			case 13: // []float64
				for _, v := range param.Value.([]float64) {
					sdata = append(sdata, prefix+val+"="+formatFloat(v))
				}
			case 14: // []bool
				for _, v := range param.Value.([]bool) {
					sdata = append(sdata, prefix+val+"="+fmt.Sprint(v))
				}
			case 21: // nested sub-XConfig — recurse with extended prefix
				sub, ok := param.Value.(*XConfig)
				if !ok || sub == nil {
					continue
				}
				sub.mutex.RLock()
				subdata := sub.buildLevel(prefix + val + ".")
				sub.mutex.RUnlock()
				if subdata != "" {
					sdata = append(sdata, subdata)
				}
			default:
				sdata = append(sdata, prefix+val+"="+fmt.Sprint(param.Value))
			}
		}
	}
	return strings.Join(sdata, "\n")
}

// Marshal returns the complete serialised text of the XConfig in the .conf
// format. The output preserves comments, blank lines, and the original
// insertion order. It can be written to a file and reloaded with LoadFile or
// LoadString without any loss of data or type information.
//
//	xc := xconfig.New()
//	xc.Set("host", "localhost")
//	xc.Set("port", 5432)
//	fmt.Print(xc.Marshal())
//	// Output:
//	// host=localhost
//	// port=5432
//	//
//
// String values that would be misinterpreted by the parser are automatically
// protected with the '"' prefix, so a round-trip is always lossless:
//
//	xc.Set("label", "true")      // string, not bool
//	text := xc.Marshal()         // produces: label="true
//	xc2 := xconfig.New()
//	xc2.LoadString(text)
//	v, _ := xc2.GetString("label")  // "true"
func (c *XConfig) Marshal() string {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return c.buildLevel("") + "\n"
}

// SaveFile serialises the XConfig and writes it to filename.
//
// The file is written with mode 0644. Comments, blank lines, and the original
// insertion order are preserved. String values that would be misinterpreted by
// the parser on reload are automatically protected with the '"' prefix, making
// the save-then-load cycle lossless.
//
//	xc := xconfig.New()
//	xc.LoadFile("app.conf")
//	xc.Set("version", "1.2.3")
//	if err := xc.SaveFile("app.conf"); err != nil {
//	    log.Fatal(err)
//	}
//
// The filename is used as it is. SaveFile returns an error if the file cannot
// be written.
func (c *XConfig) SaveFile(filename string) error {
	c.mutex.RLock()
	data := c.buildLevel("") + "\n"
	c.mutex.RUnlock()
	return os.WriteFile(filename, []byte(data), 0644)
}
