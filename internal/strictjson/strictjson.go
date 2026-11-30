// Package strictjson dekodiert signierte Metadaten streng: gültiges UTF-8,
// keine BOM, keine doppelten Schlüssel, keine unbekannten oder fehlenden
// Felder, kein Rest nach dem Wert und eine feste Größen- und Tiefengrenze.
//
// Doppelte Schlüssel werden abgelehnt, weil verschiedene Parser sie
// unterschiedlich auflösen; die geprüften Bytes müssen eindeutig sein.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"
)

// MaxDepth begrenzt die Verschachtelungstiefe.
const MaxDepth = 32

// Decode prüft data und dekodiert es in v (Zeiger auf Struktur). Jede
// Struktur muss alle ihre JSON-Felder enthalten; Felder mit dem Tag-Zusatz
// ",omitempty" sind optional.
func Decode(data []byte, maxBytes int, v any) error {
	if len(data) > maxBytes {
		return fmt.Errorf("strictjson: %d Bytes überschreiten die Grenze von %d", len(data), maxBytes)
	}
	if !utf8.Valid(data) {
		return errors.New("strictjson: kein gültiges UTF-8")
	}
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		return errors.New("strictjson: BOM nicht zulässig")
	}
	if err := checkStructure(data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("strictjson: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("strictjson: Daten nach dem JSON-Wert")
	}
	var raw any
	d2 := json.NewDecoder(bytes.NewReader(data))
	d2.UseNumber()
	if err := d2.Decode(&raw); err != nil {
		return fmt.Errorf("strictjson: %w", err)
	}
	return requireFields(reflect.TypeOf(v).Elem(), raw, "$")
}

// checkStructure läuft über alle Token und lehnt doppelte Schlüssel und zu
// tiefe Verschachtelung ab.
func checkStructure(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("strictjson: %w", err)
		}
		if n := len(stack); n > 0 && stack[n-1].isObj && stack[n-1].wantKey {
			top := stack[n-1]
			if d, ok := tok.(json.Delim); ok && d == '}' {
				stack = popAndMark(stack)
				continue
			}
			k, ok := tok.(string)
			if !ok {
				return errors.New("strictjson: Objektschlüssel erwartet")
			}
			if _, dup := top.keys[k]; dup {
				return fmt.Errorf("strictjson: doppelter Schlüssel %q", k)
			}
			top.keys[k] = struct{}{}
			top.wantKey = false
			continue
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{', '[':
				if len(stack) >= MaxDepth {
					return errors.New("strictjson: zu tief verschachtelt")
				}
				stack = append(stack, &frame{isObj: d == '{', keys: map[string]struct{}{}, wantKey: d == '{'})
			case '}', ']':
				stack = popAndMark(stack)
			}
			continue
		}
		markValue(stack)
	}
}

type frame struct {
	isObj   bool
	keys    map[string]struct{}
	wantKey bool
}

func popAndMark(stack []*frame) []*frame {
	stack = stack[:len(stack)-1]
	markValue(stack)
	return stack
}

// markValue: Nach einem Wert in einem Objekt folgt wieder ein Schlüssel.
func markValue(stack []*frame) {
	if n := len(stack); n > 0 && stack[n-1].isObj {
		stack[n-1].wantKey = true
	}
}

// requireFields prüft rekursiv, dass jedes nicht optionale Strukturfeld im
// JSON vorhanden ist.
func requireFields(t reflect.Type, raw any, path string) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		if t.Implements(textUnmarshaler) || reflect.PointerTo(t).Implements(textUnmarshaler) {
			return nil
		}
		obj, ok := raw.(map[string]any)
		if !ok {
			if raw == nil {
				return nil
			}
			return fmt.Errorf("strictjson: %s muss ein Objekt sein", path)
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			val, present := obj[name]
			if !present {
				if strings.Contains(opts, "omitempty") {
					continue
				}
				return fmt.Errorf("strictjson: Pflichtfeld %s.%s fehlt", path, name)
			}
			if err := requireFields(f.Type, val, path+"."+name); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		arr, ok := raw.([]any)
		if !ok {
			return nil
		}
		for i, e := range arr {
			if err := requireFields(t.Elem(), e, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	return nil
}

var textUnmarshaler = reflect.TypeOf((*interface{ UnmarshalText([]byte) error })(nil)).Elem()
