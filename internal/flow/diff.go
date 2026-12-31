package flow

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

// Change is one difference between two versions, in plain words.
type Change struct{ Where, What, Old, New string }

// Compare lists what a new version changes. The rules for visitors come first, because they need the second look most.
func Compare(old, now Snapshot) []Change {
	out := []Change{}
	fields := func(where string, a, b any, skip string) {
		x, y := reflect.ValueOf(a), reflect.ValueOf(b)
		for i := range x.NumField() {
			n := x.Type().Field(i).Name
			if strings.Contains(skip, " "+n+" ") {
				continue
			}
			if p, q := show(x.Field(i).Interface()), show(y.Field(i).Interface()); p != q {
				out = append(out, Change{where, n, Trunc(p, 600), Trunc(q, 600)})
			}
		}
	}
	fields("Sharing", old.Def.Rules, now.Def.Rules, "")
	fields("App", old.Def, now.Def, " Screens Rules Words ")
	for _, l := range Langs {
		n := 0
		for k, v := range now.Def.Words[l] {
			if old.Def.Words[l][k] != v {
				n++
			}
		}
		if n > 0 {
			out = append(out, Change{"Translations", LangNames[l], "", fmt.Sprintf("%d texts changed", n)})
		}
	}
	name := func(s *Screen) string { return either(s.Title, KindName[s.Kind]) }
	for i := range old.Def.Screens {
		s := &old.Def.Screens[i]
		if t, _ := now.Def.Screen(s.ID); t == nil {
			out = append(out, Change{name(s), "Screen", "there", "removed"})
		}
		for j := range s.Items {
			it := &s.Items[j]
			if _, n := now.Def.Item(it.Key); n == nil {
				out = append(out, Change{name(s), KindName[it.Kind], either(it.Label, it.Key), "removed"})
			}
		}
	}
	for i := range now.Def.Screens {
		s := &now.Def.Screens[i]
		if o, at := old.Def.Screen(s.ID); o == nil {
			out = append(out, Change{name(s), "Screen", "", "new"})
		} else {
			fields(name(s), *o, *s, " Items ")
			if at != i && order(old.Def, now.Def) {
				out = append(out, Change{name(s), "Place", UInt(at + 1), UInt(i + 1)})
			}
		}
		for j := range s.Items {
			it := &s.Items[j]
			if _, o := old.Def.Item(it.Key); o == nil {
				out = append(out, Change{name(s), KindName[it.Kind], "", "new: " + either(it.Label, it.Key)})
			} else {
				fields(name(s)+", "+either(it.Label, it.Key), *o, *it, "")
			}
		}
	}
	files := func(what string, a, b map[string]string) {
		ks := []string{}
		for k := range a {
			ks = append(ks, k)
		}
		for k := range b {
			if _, ok := a[k]; !ok {
				ks = append(ks, k)
			}
		}
		sort.Strings(ks)
		for _, k := range ks {
			if a[k] == b[k] {
				continue
			}
			gone, more := lines(a[k], b[k]), lines(b[k], a[k])
			out = append(out, Change{what + " " + k, "Lines", Trunc(strings.Join(gone, "\n"), 600), Trunc(strings.Join(more, "\n"), 600)})
		}
	}
	files("Table", old.Tables, now.Tables)
	p, q := map[string]string{}, map[string]string{}
	for k, v := range old.Papers {
		p[k] = v.Text
	}
	for k, v := range now.Papers {
		q[k] = v.Text
	}
	files("Paper", p, q)
	return out
}

func order(a, b Def) bool {
	x, y := "", ""
	for _, s := range a.Screens {
		if t, _ := b.Screen(s.ID); t != nil {
			x += s.ID + " "
		}
	}
	for _, s := range b.Screens {
		if t, _ := a.Screen(s.ID); t != nil {
			y += s.ID + " "
		}
	}
	return x != y
}

func lines(a, b string) []string {
	have := map[string]int{}
	for _, l := range strings.Split(b, "\n") {
		have[strings.TrimSpace(l)]++
	}
	out := []string{}
	for _, l := range strings.Split(a, "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if have[l] > 0 {
			have[l]--
		} else {
			out = append(out, l)
		}
	}
	return out
}

func show(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		if v {
			return "yes"
		}
		return "no"
	case int:
		return UInt(v)
	case []string:
		return strings.Join(v, ", ")
	case []Option:
		s := []string{}
		for _, o := range v {
			s = append(s, o.Key+" = "+o.Label)
		}
		return strings.Join(s, "\n")
	case []Case:
		s := []string{}
		for _, c := range v {
			s = append(s, either(c.When, "otherwise")+" → "+c.Formula)
		}
		return strings.Join(s, "\n")
	}
	b, _ := json.Marshal(v)
	if string(b) == "null" || string(b) == "[]" {
		return ""
	}
	return string(b)
}
