package orp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// This checker validates documents against the canonical schemas. POST
// /orp/validate calls ValidateMessage. GET /orp/schemas serves an embedded
// copy of those files. The checker collects every failing field, in schema
// order, up to maxFieldErrors. ValidateAgainst still returns that set as one
// error; Error() is the first field, and AsFieldErrors returns the whole set.

var (
	catalogMu sync.Mutex
	catalogs  = map[string]*catalog{}
)

var schemaAnnotations = map[string]bool{
	"$schema": true, "$id": true, "$defs": true, "$comment": true, "$ref": true,
	"title": true, "description": true, "default": true, "examples": true, "deprecated": true,
}

var schemaKeywords = map[string]bool{
	"allOf": true, "anyOf": true, "oneOf": true, "if": true, "then": true, "else": true, "not": true,
	"type": true, "const": true, "enum": true, "format": true, "pattern": true,
	"minLength": true, "maxLength": true, "minimum": true, "maximum": true,
	"minItems": true, "maxItems": true, "uniqueItems": true, "items": true,
	"required": true, "properties": true, "additionalProperties": true,
	"propertyNames": true, "minProperties": true, "maxProperties": true,
}

type schemaDoc struct {
	path string
	root any
}

type catalog struct {
	byPath   map[string]*schemaDoc
	byID     map[string]*schemaDoc
	patterns map[string]*regexp.Regexp
}

// maxFieldErrors is the most field failures one check returns. A further
// failure sets ErrorsTruncated.
const maxFieldErrors = 50

// schemaMap is a JSON object with its keys in document order.
type schemaMap struct {
	keys []string
	vals map[string]any
}

type multiInvalid struct {
	errs      []FieldError
	truncated bool
}

// FieldError is one schema failure. Path is a JSON Pointer. Message is the
// checker's own text for that field.
type FieldError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// AsFieldErrors reads every field failure from a ValidateAgainst error, in
// schema order, at most maxFieldErrors. Callers that want one failure use the
// first entry. ErrorsTruncated reports that more failures were dropped.
func AsFieldErrors(err error) []FieldError {
	var many *multiInvalid
	if errors.As(err, &many) {
		out := make([]FieldError, len(many.errs))
		copy(out, many.errs)
		return out
	}
	if err == nil {
		return nil
	}
	return []FieldError{{Path: "/", Message: err.Error()}}
}

// ErrorsTruncated reports that ValidateAgainst stopped after maxFieldErrors
// and at least one further field failed.
func ErrorsTruncated(err error) bool {
	var many *multiInvalid
	return errors.As(err, &many) && many.truncated
}

func (m *multiInvalid) Error() string {
	if len(m.errs) == 0 {
		return "invalid"
	}
	e := m.errs[0]
	if e.Path == "" || e.Path == "/" {
		return e.Message
	}
	return e.Path + ": " + e.Message
}

func (m *multiInvalid) add(path, msg string) {
	if path == "" {
		path = "/"
	}
	for _, e := range m.errs {
		if e.Path == path && e.Message == msg {
			return
		}
	}
	if len(m.errs) >= maxFieldErrors {
		m.truncated = true
		return
	}
	m.errs = append(m.errs, FieldError{Path: path, Message: msg})
}

func fieldErr(path, msg string) *multiInvalid {
	m := &multiInvalid{}
	m.add(path, msg)
	return m
}

func mergeErr(a, b error) error {
	if b == nil {
		return a
	}
	if !isInvalid(b) {
		return b
	}
	if a != nil && !isInvalid(a) {
		return a
	}
	var mb *multiInvalid
	errors.As(b, &mb)
	if a == nil {
		return mb
	}
	var ma *multiInvalid
	errors.As(a, &ma)
	for _, e := range mb.errs {
		ma.add(e.Path, e.Message)
	}
	if mb.truncated {
		ma.truncated = true
	}
	return ma
}

func hardErr(err error) bool {
	return err != nil && !isInvalid(err)
}

// ValidateAgainst checks instance against a schema file under schema/0.3.
func ValidateAgainst(schemaFile string, instance any) error {
	abs, err := filepath.Abs(schemaFile)
	if err != nil {
		return err
	}
	root, err := schemaRoot(abs)
	if err != nil {
		return err
	}
	cat, err := loadCatalog(root)
	if err != nil {
		return err
	}
	doc, ok := cat.byPath[abs]
	if !ok {
		return fmt.Errorf("schema not loaded: %s", abs)
	}
	return cat.check(abs, doc.root, instance, "")
}

var (
	schemaOnce sync.Once
	schemaDir  string
	schemaErr  error
)

// ValidateMessage checks one ORP envelope with the embedded message schema.
// orp "0.4" uses the 0.4 message schema. Every other value uses 0.3, which
// then reports the version field itself when it is not 0.3.
func ValidateMessage(instance any) error {
	root, err := messageSchemaDir()
	if err != nil {
		return err
	}
	version := "0.3"
	if obj, ok := instance.(map[string]any); ok {
		if v, _ := obj["orp"].(string); v == "0.4" {
			version = "0.4"
		}
	}
	return ValidateAgainst(filepath.Join(root, version, "message.schema.json"), instance)
}

// messageSchemaDir lays the embedded schemas out as schema/0.3 and schema/0.4
// once, so the existing file loader can resolve $ref. The copy is not a
// database write.
func messageSchemaDir() (string, error) {
	schemaOnce.Do(func() {
		dir, err := os.MkdirTemp("", "orp-schemas-")
		if err != nil {
			schemaErr = err
			return
		}
		err = fs.WalkDir(publicBundle, "bundled/schemas", func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := strings.TrimPrefix(path, "bundled/schemas")
			rel = strings.TrimPrefix(rel, "/")
			if rel == "" {
				return nil
			}
			dest := filepath.Join(dir, "0.3", rel)
			if rel == "0.4" || strings.HasPrefix(rel, "0.4/") {
				dest = filepath.Join(dir, rel)
			}
			if entry.IsDir() {
				return os.MkdirAll(dest, 0o755)
			}
			raw, err := publicBundle.ReadFile(path)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			return os.WriteFile(dest, raw, 0o644)
		})
		if err != nil {
			schemaErr = err
			return
		}
		schemaDir = dir
	})
	return schemaDir, schemaErr
}

func schemaRoot(file string) (string, error) {
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "defs.schema.json")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("defs.schema.json not found")
		}
		dir = parent
	}
}

func loadCatalog(root string) (*catalog, error) {
	catalogMu.Lock()
	defer catalogMu.Unlock()
	if cat, ok := catalogs[root]; ok {
		return cat, nil
	}
	cat := &catalog{
		byPath:   map[string]*schemaDoc{},
		byID:     map[string]*schemaDoc{},
		patterns: map[string]*regexp.Regexp{},
	}
	if err := walkSchemaDir(cat, root); err != nil {
		return nil, err
	}
	// 0.4 schemas $ref the 0.3 defs by absolute $id. Index that sibling too.
	if filepath.Base(root) == "0.4" {
		sibling := filepath.Join(filepath.Dir(root), "0.3")
		if info, err := os.Stat(sibling); err == nil && info.IsDir() {
			if err := walkSchemaDir(cat, sibling); err != nil {
				return nil, err
			}
		}
	}
	catalogs[root] = cat
	return cat, nil
}

func walkSchemaDir(cat *catalog, root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		node, err := decodeSchema(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		doc := &schemaDoc{path: abs, root: node}
		cat.byPath[abs] = doc
		if obj, ok := node.(schemaMap); ok {
			if id, ok := obj.vals["$id"].(string); ok && id != "" {
				cat.byID[id] = doc
			}
		}
		return nil
	})
}

func (cat *catalog) check(file string, schema any, instance any, path string) error {
	switch s := schema.(type) {
	case bool:
		if s {
			return nil
		}
		return fieldErr(path, "schema is false")
	case schemaMap:
		return cat.checkMap(file, s, instance, path)
	case map[string]any:
		return cat.checkMap(file, schemaMapFrom(s), instance, path)
	default:
		return fmt.Errorf("schema at %s is %T", path, schema)
	}
}

func (cat *catalog) checkMap(file string, schema schemaMap, instance any, path string) error {
	for _, key := range schema.keys {
		if schemaAnnotations[key] || schemaKeywords[key] {
			continue
		}
		return fmt.Errorf("unknown keyword %q in %s", key, file)
	}
	var acc error
	if ref, ok := schema.vals["$ref"].(string); ok {
		targetFile, target, err := cat.resolve(file, ref)
		if err != nil {
			return err
		}
		acc = mergeErr(acc, cat.check(targetFile, target, instance, path))
		if hardErr(acc) {
			return acc
		}
	}
	acc = mergeErr(acc, cat.checkType(schema, instance, path))
	if hardErr(acc) {
		return acc
	}
	if value, ok := schema.vals["const"]; ok && !sameValue(instance, value) {
		acc = mergeErr(acc, fieldErr(path, "const mismatch"))
	}
	if raw, ok := schema.vals["enum"]; ok {
		items, _ := raw.([]any)
		matched := false
		for _, item := range items {
			if sameValue(instance, item) {
				matched = true
				break
			}
		}
		if !matched {
			acc = mergeErr(acc, fieldErr(path, "not in enum"))
		}
	}
	acc = mergeErr(acc, cat.checkString(schema, instance, path))
	if hardErr(acc) {
		return acc
	}
	acc = mergeErr(acc, cat.checkNumber(schema, instance, path))
	if hardErr(acc) {
		return acc
	}
	acc = mergeErr(acc, cat.checkArray(file, schema, instance, path))
	if hardErr(acc) {
		return acc
	}
	acc = mergeErr(acc, cat.checkObject(file, schema, instance, path))
	if hardErr(acc) {
		return acc
	}
	if raw, ok := schema.vals["allOf"].([]any); ok {
		for _, sub := range raw {
			acc = mergeErr(acc, cat.check(file, sub, instance, path))
			if hardErr(acc) {
				return acc
			}
		}
	}
	if raw, ok := schema.vals["anyOf"].([]any); ok {
		var first error
		matched := false
		for _, sub := range raw {
			err := cat.check(file, sub, instance, path)
			if err == nil {
				matched = true
				break
			}
			if hardErr(err) {
				return err
			}
			if first == nil {
				first = err
			}
		}
		if !matched {
			acc = mergeErr(acc, fieldErr(path, "no anyOf matched ("+first.Error()+")"))
		}
	}
	if raw, ok := schema.vals["oneOf"].([]any); ok {
		matched := 0
		var first error
		for _, sub := range raw {
			err := cat.check(file, sub, instance, path)
			if err == nil {
				matched++
				continue
			}
			if hardErr(err) {
				return err
			}
			if first == nil {
				first = err
			}
		}
		if matched != 1 {
			detail := ""
			if first != nil {
				detail = " (" + first.Error() + ")"
			}
			acc = mergeErr(acc, fieldErr(path, fmt.Sprintf("oneOf matched %d%s", matched, detail)))
		}
	}
	if ifSchema, ok := schema.vals["if"]; ok {
		err := cat.check(file, ifSchema, instance, path)
		if err == nil {
			if thenSchema, ok := schema.vals["then"]; ok {
				acc = mergeErr(acc, cat.check(file, thenSchema, instance, path))
				if hardErr(acc) {
					return acc
				}
			}
		} else if hardErr(err) {
			return err
		} else if elseSchema, ok := schema.vals["else"]; ok {
			acc = mergeErr(acc, cat.check(file, elseSchema, instance, path))
			if hardErr(acc) {
				return acc
			}
		}
	}
	if notSchema, ok := schema.vals["not"]; ok {
		err := cat.check(file, notSchema, instance, path)
		if err == nil {
			acc = mergeErr(acc, fieldErr(path, "must not match"))
		} else if hardErr(err) {
			return err
		}
	}
	return acc
}

func (cat *catalog) checkType(schema schemaMap, instance any, path string) error {
	raw, ok := schema.vals["type"]
	if !ok {
		return nil
	}
	types := []string{}
	switch v := raw.(type) {
	case string:
		types = []string{v}
	case []any:
		for _, item := range v {
			text, ok := item.(string)
			if !ok {
				return fmt.Errorf("type entry %T", item)
			}
			types = append(types, text)
		}
	default:
		return fmt.Errorf("type is %T", raw)
	}
	for _, typ := range types {
		if typeOK(typ, instance) {
			return nil
		}
	}
	return fieldErr(path, "type is not "+strings.Join(types, "|"))
}

func typeOK(typ string, instance any) bool {
	switch typ {
	case "object":
		_, ok := instance.(map[string]any)
		return ok
	case "array":
		_, ok := instance.([]any)
		return ok
	case "string":
		_, ok := instance.(string)
		return ok
	case "boolean":
		_, ok := instance.(bool)
		return ok
	case "null":
		return instance == nil
	case "number":
		_, ok := asFloat(instance)
		return ok
	case "integer":
		return isInteger(instance)
	default:
		return false
	}
}

func isInteger(value any) bool {
	n, ok := asFloat(value)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
		return false
	}
	return n == math.Trunc(n)
}

func asFloat(value any) (float64, bool) {
	switch n := value.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func (cat *catalog) checkString(schema schemaMap, instance any, path string) error {
	_, stringRule := schema.vals["minLength"]
	_, stringRule2 := schema.vals["maxLength"]
	_, stringRule3 := schema.vals["pattern"]
	_, stringRule4 := schema.vals["format"]
	if !stringRule && !stringRule2 && !stringRule3 && !stringRule4 {
		return nil
	}
	text, ok := instance.(string)
	if !ok {
		return fieldErr(path, "expected a string")
	}
	var acc error
	count := utf8.RuneCountInString(text)
	if raw, ok := schema.vals["minLength"]; ok {
		n, _ := asFloat(raw)
		if count < int(n) {
			acc = mergeErr(acc, fieldErr(path, "shorter than minLength"))
		}
	}
	if raw, ok := schema.vals["maxLength"]; ok {
		n, _ := asFloat(raw)
		if count > int(n) {
			acc = mergeErr(acc, fieldErr(path, "longer than maxLength"))
		}
	}
	if expr, ok := schema.vals["pattern"].(string); ok {
		match, err := cat.matcher(expr)
		if err != nil {
			return err
		}
		if !match(text) {
			acc = mergeErr(acc, fieldErr(path, "pattern mismatch"))
		}
	}
	if format, ok := schema.vals["format"].(string); ok {
		switch format {
		case "date-time":
			if _, err := time.Parse(time.RFC3339Nano, text); err != nil {
				acc = mergeErr(acc, fieldErr(path, "not a date-time"))
			}
		case "uri":
			parsed, err := url.Parse(text)
			if err != nil || parsed.Scheme == "" || parsed.Host == "" {
				acc = mergeErr(acc, fieldErr(path, "not a uri"))
			}
		default:
			return fmt.Errorf("unknown format %s", format)
		}
	}
	return acc
}

func (cat *catalog) matcher(expr string) (func(string) bool, error) {
	if strings.Contains(expr, "(?!") || strings.Contains(expr, "(?=") {
		if strings.HasPrefix(expr, "^P") {
			return isoDuration, nil
		}
		return nil, fmt.Errorf("unsupported lookahead in %s", expr)
	}
	if re, ok := cat.patterns[expr]; ok {
		return re.MatchString, nil
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	cat.patterns[expr] = re
	return re.MatchString, nil
}

func (cat *catalog) checkNumber(schema schemaMap, instance any, path string) error {
	_, hasMin := schema.vals["minimum"]
	_, hasMax := schema.vals["maximum"]
	if !hasMin && !hasMax {
		return nil
	}
	n, ok := asFloat(instance)
	if !ok {
		return fieldErr(path, "expected a number")
	}
	var acc error
	if raw, ok := schema.vals["minimum"]; ok {
		bound, _ := asFloat(raw)
		if n < bound {
			acc = mergeErr(acc, fieldErr(path, "below minimum"))
		}
	}
	if raw, ok := schema.vals["maximum"]; ok {
		bound, _ := asFloat(raw)
		if n > bound {
			acc = mergeErr(acc, fieldErr(path, "above maximum"))
		}
	}
	return acc
}

func (cat *catalog) checkArray(file string, schema schemaMap, instance any, path string) error {
	_, hasMin := schema.vals["minItems"]
	_, hasMax := schema.vals["maxItems"]
	_, hasUnique := schema.vals["uniqueItems"]
	_, hasItems := schema.vals["items"]
	if !hasMin && !hasMax && !hasUnique && !hasItems {
		return nil
	}
	items, ok := instance.([]any)
	if !ok {
		return fieldErr(path, "expected an array")
	}
	var acc error
	if raw, ok := schema.vals["minItems"]; ok {
		n, _ := asFloat(raw)
		if len(items) < int(n) {
			acc = mergeErr(acc, fieldErr(path, "fewer than minItems"))
		}
	}
	if raw, ok := schema.vals["maxItems"]; ok {
		n, _ := asFloat(raw)
		if len(items) > int(n) {
			acc = mergeErr(acc, fieldErr(path, "more than maxItems"))
		}
	}
	if unique, _ := schema.vals["uniqueItems"].(bool); unique {
		for i := 0; i < len(items); i++ {
			for j := i + 1; j < len(items); j++ {
				if sameValue(items[i], items[j]) {
					acc = mergeErr(acc, fieldErr(path, "items are not unique"))
					break
				}
			}
		}
	}
	if itemSchema, ok := schema.vals["items"]; ok {
		for i, item := range items {
			acc = mergeErr(acc, cat.check(file, itemSchema, item, path+"/"+strconv.Itoa(i)))
			if hardErr(acc) {
				return acc
			}
		}
	}
	return acc
}

func (cat *catalog) checkObject(file string, schema schemaMap, instance any, path string) error {
	_, hasReq := schema.vals["required"]
	_, hasProps := schema.vals["properties"]
	_, hasAdd := schema.vals["additionalProperties"]
	_, hasNames := schema.vals["propertyNames"]
	_, hasMin := schema.vals["minProperties"]
	_, hasMax := schema.vals["maxProperties"]
	if !hasReq && !hasProps && !hasAdd && !hasNames && !hasMin && !hasMax {
		return nil
	}
	obj, ok := instance.(map[string]any)
	if !ok {
		return fieldErr(path, "expected an object")
	}
	var acc error
	if raw, ok := schema.vals["minProperties"]; ok {
		n, _ := asFloat(raw)
		if len(obj) < int(n) {
			acc = mergeErr(acc, fieldErr(path, "fewer than minProperties"))
		}
	}
	if raw, ok := schema.vals["maxProperties"]; ok {
		n, _ := asFloat(raw)
		if len(obj) > int(n) {
			acc = mergeErr(acc, fieldErr(path, "more than maxProperties"))
		}
	}
	props := schemaMapFrom(schema.vals["properties"])
	if raw, ok := schema.vals["required"].([]any); ok {
		for _, item := range raw {
			name, _ := item.(string)
			if _, present := obj[name]; !present {
				acc = mergeErr(acc, fieldErr(joinPointer(path, name), "required"))
			}
		}
	}
	for _, name := range props.keys {
		value, present := obj[name]
		if !present {
			continue
		}
		acc = mergeErr(acc, cat.check(file, props.vals[name], value, joinPointer(path, name)))
		if hardErr(acc) {
			return acc
		}
	}
	if add, ok := schema.vals["additionalProperties"]; ok {
		extra := make([]string, 0)
		for name := range obj {
			if _, known := props.vals[name]; known {
				continue
			}
			extra = append(extra, name)
		}
		sort.Strings(extra)
		for _, name := range extra {
			switch rule := add.(type) {
			case bool:
				if !rule {
					acc = mergeErr(acc, fieldErr(joinPointer(path, name), "additional property"))
				}
			default:
				acc = mergeErr(acc, cat.check(file, rule, obj[name], joinPointer(path, name)))
				if hardErr(acc) {
					return acc
				}
			}
		}
	}
	if names, ok := schema.vals["propertyNames"]; ok {
		ordered := make([]string, 0, len(obj))
		for name := range obj {
			ordered = append(ordered, name)
		}
		sort.Strings(ordered)
		for _, name := range ordered {
			acc = mergeErr(acc, cat.check(file, names, name, joinPointer(path, name)))
			if hardErr(acc) {
				return acc
			}
		}
	}
	return acc
}

func (cat *catalog) resolve(baseFile, ref string) (string, any, error) {
	filePart, frag, _ := strings.Cut(ref, "#")
	target := baseFile
	if filePart != "" {
		if strings.Contains(filePart, "://") {
			doc, ok := cat.byID[filePart]
			if !ok {
				return "", nil, fmt.Errorf("unknown schema id %s", filePart)
			}
			target = doc.path
		} else {
			joined := filepath.Join(filepath.Dir(baseFile), filepath.FromSlash(filePart))
			abs, err := filepath.Abs(joined)
			if err != nil {
				return "", nil, err
			}
			target = abs
		}
	}
	doc, ok := cat.byPath[target]
	if !ok {
		return "", nil, fmt.Errorf("schema file not loaded: %s", target)
	}
	node, err := walkPointer(doc.root, frag)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", ref, err)
	}
	return target, node, nil
}

func walkPointer(node any, frag string) (any, error) {
	if frag == "" {
		return node, nil
	}
	if !strings.HasPrefix(frag, "/") {
		return nil, fmt.Errorf("bad pointer %q", frag)
	}
	for _, raw := range strings.Split(frag, "/")[1:] {
		token := strings.ReplaceAll(raw, "~1", "/")
		token = strings.ReplaceAll(token, "~0", "~")
		switch cur := node.(type) {
		case schemaMap:
			next, ok := cur.vals[token]
			if !ok {
				return nil, fmt.Errorf("missing %s", token)
			}
			node = next
		case map[string]any:
			next, ok := cur[token]
			if !ok {
				return nil, fmt.Errorf("missing %s", token)
			}
			node = next
		case []any:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(cur) {
				return nil, fmt.Errorf("bad index %s", token)
			}
			node = cur[index]
		default:
			return nil, fmt.Errorf("cannot walk into %T", node)
		}
	}
	return node, nil
}

func joinPointer(path, name string) string {
	return path + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
}

func sameValue(a, b any) bool {
	af, aok := asFloat(a)
	bf, bok := asFloat(b)
	if aok || bok {
		return aok && bok && af == bf
	}
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(rawA) == string(rawB)
}

func isInvalid(err error) bool {
	var target *multiInvalid
	return errors.As(err, &target)
}

func schemaMapFrom(v any) schemaMap {
	switch s := v.(type) {
	case schemaMap:
		return s
	case map[string]any:
		keys := make([]string, 0, len(s))
		for key := range s {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		return schemaMap{keys: keys, vals: s}
	default:
		return schemaMap{vals: map[string]any{}}
	}
}

func decodeSchema(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	value, err := readSchema(dec)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing schema json")
	}
	return value, nil
}

func readSchema(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		if n, ok := tok.(json.Number); ok {
			f, err := n.Float64()
			if err != nil {
				return nil, err
			}
			return f, nil
		}
		return tok, nil
	}
	if delim == '{' {
		obj := schemaMap{vals: map[string]any{}}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyTok.(string)
			if !ok {
				return nil, fmt.Errorf("schema key %T", keyTok)
			}
			val, err := readSchema(dec)
			if err != nil {
				return nil, err
			}
			obj.keys = append(obj.keys, key)
			obj.vals[key] = val
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return obj, nil
	}
	arr := []any{}
	for dec.More() {
		val, err := readSchema(dec)
		if err != nil {
			return nil, err
		}
		arr = append(arr, val)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return arr, nil
}

// isoDuration accepts the ORP duration pattern. Go's RE2 cannot compile the
// lookaheads in that pattern.
func isoDuration(s string) bool {
	if len(s) < 2 || s[0] != 'P' {
		return false
	}
	body := s[1:]
	date, timePart, hasT := strings.Cut(body, "T")
	if !consumeOrdered(date, "YMWD") {
		return false
	}
	if !hasT {
		return date != ""
	}
	if timePart == "" || timePart[0] < '0' || timePart[0] > '9' {
		return false
	}
	return consumeOrdered(timePart, "HMS")
}

func consumeOrdered(s, units string) bool {
	i := 0
	for _, unit := range units {
		if i >= len(s) || s[i] < '0' || s[i] > '9' {
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j < len(s) && rune(s[j]) == unit {
			i = j + 1
		}
	}
	return i == len(s)
}
