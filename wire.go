package august

import (
	"context"
	"maps"
	"slices"
	"strings"
)

const (
	blobSuffix = "_blob"
	itemKey    = "item"
	strange    = "?"
)

type stored struct {
	Forms
	spec *Spec
}

func (d *Desk) forms() stored { return stored{d.Forms, d.Spec} }

func (s stored) Read(ctx context.Context, form string) (Board, error) {
	b, err := s.Forms.Read(ctx, form)
	b.Keys = s.spec.Decode(b.Keys)
	return b, err
}

func (s stored) Write(ctx context.Context, form string, from Board, to map[string]any) error {
	from.Keys = s.spec.Encode(from.Keys)
	return s.Forms.Write(ctx, form, from, s.spec.Encode(to))
}

func (s stored) Mint(ctx context.Context, keys map[string]any) (string, error) {
	return s.Forms.Mint(ctx, s.spec.Encode(keys))
}

func (s stored) History(ctx context.Context, form string) ([]Writing, error) {
	log, err := s.Forms.History(ctx, form)
	for i := range log {
		log[i].Keys = s.spec.Decode(log[i].Keys)
	}
	return log, err
}

func (s *Spec) Encode(keys map[string]any) map[string]any {
	return s.keyed(keys, func(shape string, body object) object { return s.recast(shape, body, encoding{s}) })
}

func (s *Spec) Decode(keys map[string]any) map[string]any {
	return s.keyed(keys, func(shape string, body object) object { return s.recast(shape, body, decoding{s}) })
}

func (s *Spec) EncodeView(v View) View {
	v.Issue = s.recast("issue", v.Issue, encoding{s})
	children := make([]View, len(v.Children))
	for i, child := range v.Children {
		children[i] = s.EncodeView(child)
	}
	if v.Children = children; len(children) == 0 {
		v.Children = nil
	}
	return v
}

func (s *Spec) keyed(keys object, cast func(string, object) object) object {
	if keys == nil {
		return nil
	}
	out := maps.Clone(keys)
	for key, shape := range map[string]string{s.FormKey: "issue", s.BlobKey: "blob", s.IndexKey: "index", s.WaitsKey: "waits"} {
		if body := asObject(keys[key]); body != nil {
			out[key] = cast(shape, body)
		}
	}
	return out
}

type direction interface {
	enum(list, value string) string
	text(body object, name string)
	child(entry object) (inner object, wrap func(object) object)
}

func (s *Spec) recast(shape string, body object, to direction) object {
	out := maps.Clone(body)
	for _, f := range s.Shapes[shape] {
		value, there := body[f.Name]
		switch f.Kind {
		case "text":
			to.text(out, f.Name)
			continue
		case "enum":
			if name, ok := value.(string); ok {
				out[f.Name] = to.enum(f.Of, name)
			}
			continue
		}
		inner := asObject(value)
		if !there || inner == nil {
			continue
		}
		switch f.Kind {
		case "object":
			out[f.Name] = s.recast(f.Of, inner, to)
		case "map":
			entries := object{}
			for key, entry := range inner {
				entries[key] = entry
				if one := asObject(entry); one != nil {
					entries[key] = s.recastEntry(f.Of, one, to)
				}
			}
			out[f.Name] = entries
		}
	}
	return out
}

func (s *Spec) recastEntry(shape string, entry object, to direction) object {
	if shape != "child" {
		return s.recast(shape, entry, to)
	}
	item, wrap := to.child(entry)
	if item == nil {
		return wrap(nil)
	}
	return wrap(s.recast("issue", item, to))
}

type encoding struct{ spec *Spec }

func (e encoding) enum(list, value string) string {
	if slices.Contains(e.spec.names(list), value) {
		return enumName(value)
	}
	return strings.TrimPrefix(value, strange)
}

func (encoding) text(body object, name string) {
	if blob := asObject(body[name]); blob != nil {
		if odd := asObject(blob[strange]); odd != nil && len(blob) == 1 {
			body[name] = odd
			return
		}
		delete(body, name)
		body[name+blobSuffix] = blob
	}
}

func (encoding) child(entry object) (object, func(object) object) {
	if odd := asObject(entry[strange]); odd != nil && len(entry) == 1 {
		return nil, func(object) object { return odd }
	}
	if entry["form"] != nil {
		return nil, func(object) object { return entry }
	}
	return entry, func(item object) object { return object{itemKey: item} }
}

type decoding struct{ spec *Spec }

func (d decoding) enum(list, value string) string {
	for _, name := range d.spec.names(list) {
		if enumName(name) == value {
			return name
		}
	}
	return strange + value
}

func (decoding) text(body object, name string) {
	if odd := asObject(body[name]); odd != nil {
		body[name] = object{strange: odd}
	}
	blob := asObject(body[name+blobSuffix])
	if _, both := body[name]; blob != nil && !both {
		delete(body, name+blobSuffix)
		body[name] = blob
	}
}

func (decoding) child(entry object) (object, func(object) object) {
	if item := asObject(entry[itemKey]); item != nil && item["form"] == nil && len(entry) == 1 {
		return item, func(item object) object { return item }
	}
	_, signpost := entry["moved"].(bool)
	if _, pointer := entry["form"].(string); pointer && (len(entry) == 1 || signpost && len(entry) == 2) {
		return nil, func(object) object { return entry }
	}
	return nil, func(object) object { return object{strange: entry} }
}

func enumName(name string) string {
	return strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}
