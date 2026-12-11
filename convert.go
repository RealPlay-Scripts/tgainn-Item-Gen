package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Item is one tgiann-inventory item.
type Item struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Weight      int    `json:"weight"`
	Type        string `json:"type"`
	Image       string `json:"image"`
	Unique      bool   `json:"unique"`
	Useable     bool   `json:"useable"`
	ShouldClose bool   `json:"shouldClose"`
	Description string `json:"description"`
	AmmoType    string `json:"ammotype,omitempty"`
	WeaponType  string `json:"weapontype,omitempty"`
	Decay       int    `json:"decay,omitempty"`

	Metadata map[string]interface{} `json:"metadata,omitempty"`

	ammoItem     string // ammo item the weapon uses (ox ammoname)
	buttons      []Button
	addFn        string
	removeFn     string
	exports      []string // client/server exports from ox items
	hadFunctions bool     // functions that could not be carried over
	source       string
}

// Button is a right-click button copied from the source item.
type Button struct {
	Label  string // Lua expression for the label
	Group  string
	Action string // Lua source of the function
}

type Options struct {
	WebpImages bool
	Merge      bool   // keep entries already in the output file
	Format     string // "json" or "lua"
	ItemCode   bool   // also write configItemCode (buttons/callbacks)
	AmmoConfig bool   // also write configAmmo (ammo items)
	Metadata   bool   // copy item metadata
}

type Result struct {
	Items    map[string]*Item
	Log      []string
	Warnings []string
}

func (r *Result) logf(f string, a ...interface{}) { r.Log = append(r.Log, fmt.Sprintf(f, a...)) }
func (r *Result) warnf(f string, a ...interface{}) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(f, a...))
}

func NewResult() *Result { return &Result{Items: map[string]*Item{}} }

// ---------------------------------------------------------------- input

// AddFile reads one source file and merges its items into r.
func (r *Result) AddFile(path string, opt Options) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(data)
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(path))
	var items []*Item
	switch {
	case ext == ".sql" || (ext != ".lua" && ext != ".json" && regexp.MustCompile(`(?i)insert\s+into`).MatchString(src)):
		items, err = readSQL(src)
	case ext == ".json" || (ext != ".lua" && strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(src, "\xEF\xBB\xBF")), "{")) && json.Valid([]byte(strings.TrimPrefix(src, "\xEF\xBB\xBF"))):
		items, err = readJSON(src)
	default:
		items, err = readLua(src)
	}
	if err != nil {
		return fmt.Errorf("%s: %v", base, err)
	}
	if len(items) == 0 {
		return fmt.Errorf("%s: no items found in this file", base)
	}
	counts := map[string]int{}
	added, merged, ignored := 0, 0, 0
	for _, it := range items {
		if notAnItem[strings.ToLower(cleanName(it.Name))] {
			ignored++
			continue
		}
		it.source = base
		finishItem(it, opt)
		counts[it.Type]++
		if old, ok := r.Items[it.Name]; ok {
			mergeInto(old, it)
			merged++
		} else {
			r.Items[it.Name] = it
			added++
		}
		if !opt.Metadata {
			it.Metadata = nil
		}
		if it.hadFunctions {
			r.warnf("%s: '%s' has Lua code that can't be moved automatically (e.g. client/server usage code) - redo it with Hooks or configItemCode.lua", base, it.Name)
		}
	}
	var parts []string
	for _, k := range []string{"item", "weapon", "ammo", "attachment"} {
		if counts[k] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[k], plural(k, counts[k])))
		}
	}
	msg := fmt.Sprintf("%s: %s", base, strings.Join(parts, ", "))
	if merged > 0 {
		msg += fmt.Sprintf(" (%d merged with items already loaded)", merged)
	}
	if ignored > 0 {
		msg += fmt.Sprintf(" - ignored %d death causes/fists that are not items", ignored)
	}
	r.logf("%s", msg)
	return nil
}

func plural(k string, n int) string {
	if n == 1 {
		return k
	}
	return k + "s"
}

func readLua(src string) ([]*Item, error) {
	tables, err := FindTables(src)
	if err != nil {
		return nil, err
	}
	var items []*Item
	for _, ft := range tables {
		hint := strings.ToLower(ft.Target)
		if ft.Target == "return" {
			hint = ""
		}
		// a single item: Items['water'] = { label = ... } or AddItem('water', {...})
		name := ""
		if ft.NameHint != "" {
			name = ft.NameHint
		} else if ft.Target != "return" && (strings.Contains(ft.Target, ".") || strings.Contains(ft.Target, "[")) {
			name = ft.LastKey
		}
		if looksLikeItem(ft.Table) && (name != "" || ft.Table.Str("name") != "") && !looksLikeItemMap(ft.Table) {
			items = append(items, tableToItem(firstNonEmpty(ft.Table.Str("name"), name), ft.Table, parentHint(ft.Target)))
			continue
		}
		items = append(items, collectItems(ft.Table, hint, 0)...)
	}
	return dedupe(items), nil
}

func parentHint(target string) string {
	// Items.Weapons['weapon_x'] -> "items.weapons"
	t := strings.ToLower(target)
	if i := strings.LastIndexAny(t, ".["); i > 0 {
		return t[:i]
	}
	return ""
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func looksLikeItem(t *Table) bool {
	if t == nil {
		return false
	}
	if notItemTable(t) {
		return false
	}
	if _, ok := t.Get("label"); ok {
		return true
	}
	if _, ok := t.Get("Label"); ok {
		return true
	}
	return false
}

// notItemTable spots stashes, shops, crafting benches, jobs etc. (they have labels too).
func notItemTable(t *Table) bool {
	for _, k := range []string{"coords", "target", "locations", "points", "grades", "defaultDuty", "slots"} {
		if _, ok := t.Get(k); ok {
			return true
		}
	}
	return false
}

func looksLikeItemMap(t *Table) bool {
	sub, itemish := 0, 0
	for _, f := range t.Fields {
		if tt, ok := f.Val.(*Table); ok {
			sub++
			if looksLikeItem(tt) {
				itemish++
			}
		}
	}
	return itemish > 0 && itemish*2 >= sub
}

// collectItems walks a table and returns everything that looks like an item.
func collectItems(t *Table, hint string, depth int) []*Item {
	if t == nil || depth > 5 || notItemTable(t) {
		return nil
	}
	var out []*Item
	if looksLikeItemMap(t) {
		for _, f := range t.Fields {
			tt, ok := f.Val.(*Table)
			if !ok || !looksLikeItem(tt) {
				continue
			}
			key := ""
			switch k := f.Key.(type) {
			case string:
				key = k
			}
			name := firstNonEmpty(tt.Str("name"), key)
			if name == "" {
				continue
			}
			out = append(out, tableToItem(name, tt, hint))
		}
		// some files nest more lists next to the items; keep walking non-item subtables
	}
	for _, f := range t.Fields {
		tt, ok := f.Val.(*Table)
		if !ok || looksLikeItem(tt) {
			continue
		}
		k, _ := f.Key.(string)
		out = append(out, collectItems(tt, strings.ToLower(strings.TrimSpace(hint+"."+k)), depth+1)...)
	}
	return out
}

func dedupe(items []*Item) []*Item {
	seen := map[string]*Item{}
	var out []*Item
	for _, it := range items {
		n := cleanName(it.Name)
		if n == "" {
			continue
		}
		if old, ok := seen[n]; ok {
			mergeInto(old, it)
			continue
		}
		seen[n] = it
		out = append(out, it)
	}
	return out
}

// tableToItem maps any known source format to a tgiann item.
func tableToItem(name string, t *Table, hint string) *Item {
	it := &Item{Name: name}
	it.Label = firstNonEmpty(t.Str("label"), name)
	if w, ok := t.Num("weight"); ok {
		it.Weight = int(math.Round(w))
	}
	it.Description = firstNonEmpty(t.Str("description"), t.Str("desc"))
	client := t.Sub("client")
	server := t.Sub("server")
	it.Image = t.Str("image")
	if it.Image == "" && client != nil {
		it.Image = client.Str("image")
	}
	srcType := strings.ToLower(t.Str("type"))

	// type
	lname := strings.ToLower(name)
	switch {
	case srcType == "weapon" || strings.Contains(hint, "weapon") || strings.HasPrefix(lname, "weapon_"):
		it.Type = "weapon"
	case srcType == "ammo" || strings.Contains(hint, "ammo") || strings.HasPrefix(lname, "ammo-") || strings.HasSuffix(lname, "_ammo") || strings.HasPrefix(lname, "ammo_"):
		it.Type = "ammo"
	case srcType == "attachment" || srcType == "component" || strings.Contains(hint, "component") || strings.Contains(hint, "attachment") || (client != nil && client.Sub("component") != nil):
		it.Type = "attachment"
	default:
		it.Type = "item"
	}
	// Plain words like 'weapon' in a parent table name can be misleading for things
	// like ox's Ammo entries named WEAPON_SNOWBALL; the explicit hint wins there.
	if strings.HasSuffix(hint, "ammo") {
		it.Type = "ammo"
	}

	// unique
	if v, ok := t.Bool("unique"); ok {
		it.Unique = v
	} else if v, ok := t.Bool("stack"); ok {
		it.Unique = !v
	}
	if it.Type == "weapon" {
		it.Unique = true
	}

	// useable
	if v, ok := t.Bool("useable"); ok {
		it.Useable = v
	} else if v, ok := t.Bool("usable"); ok {
		it.Useable = v
	} else if it.Type == "item" {
		if client != nil {
			for _, k := range []string{"export", "status", "usetime", "anim", "event"} {
				if _, ok := client.Get(k); ok {
					it.Useable = true
				}
			}
		}
		if server != nil {
			if _, ok := server.Get("export"); ok {
				it.Useable = true
			}
		}
		if c, ok := t.Num("consume"); ok && c > 0 {
			it.Useable = true
		}
	}

	// shouldClose
	if v, ok := t.Bool("shouldClose"); ok {
		it.ShouldClose = v
	} else if v, ok := t.Bool("close"); ok {
		it.ShouldClose = v
	} else {
		it.ShouldClose = it.Useable
	}

	// weapon info
	it.WeaponType = t.Str("weapontype")
	if it.Type == "weapon" {
		it.AmmoType = weaponAmmoType(name, t.Str("ammotype"), t.Str("ammoname"))
		if a := strings.ToLower(t.Str("ammoname")); a != "" && !strings.HasPrefix(a, "weapon_") {
			it.ammoItem = cleanName(a)
		}
	} else if it.Type == "ammo" {
		it.AmmoType = ammoItemType(name, t.Str("ammotype"))
	}

	// decay (ox: degrade in minutes, qb: decay)
	if d, ok := t.Num("decay"); ok && d > 0 {
		it.Decay = int(d)
	} else if d, ok := t.Num("degrade"); ok && d > 0 {
		it.Decay = int(d)
	}

	// buttons (ox: buttons = { { label, group, action = function(slot) end } })
	if bt := t.Sub("buttons"); bt != nil {
		for _, f := range bt.Fields {
			b, ok := f.Val.(*Table)
			if !ok {
				continue
			}
			fn, ok := mustGet(b, "action").(Func)
			if !ok || fn.Src == "" {
				continue
			}
			lv, _ := b.Get("label")
			it.buttons = append(it.buttons, Button{Label: luaValue(lv, 2), Group: b.Str("group"), Action: fn.Src})
		}
	}
	// add/remove callbacks (ox: client.add / client.remove, or top level)
	for _, src := range []*Table{t, client} {
		if src == nil {
			continue
		}
		if fn, ok := mustGet(src, "add").(Func); ok && it.addFn == "" {
			it.addFn = fn.Src
		}
		if fn, ok := mustGet(src, "remove").(Func); ok && it.removeFn == "" {
			it.removeFn = fn.Src
		}
	}
	if client != nil && client.Str("export") != "" {
		it.exports = append(it.exports, "client: "+client.Str("export"))
	}
	if server != nil && server.Str("export") != "" {
		it.exports = append(it.exports, "server: "+server.Str("export"))
	}

	// metadata (ox: metadata, qb: info)
	for _, k := range []string{"metadata", "info"} {
		if m := t.Sub(k); m != nil {
			if mv, ok := tableToGo(m).(map[string]interface{}); ok && len(mv) > 0 {
				it.Metadata = mv
				break
			}
		}
	}

	it.hadFunctions = hasOtherFunc(t, 0)
	return it
}

func mustGet(t *Table, k string) interface{} {
	v, _ := t.Get(k)
	return v
}

// hasOtherFunc reports functions other than buttons and add/remove callbacks.
func hasOtherFunc(t *Table, depth int) bool {
	if depth > 6 {
		return false
	}
	for _, f := range t.Fields {
		k, _ := f.Key.(string)
		if depth == 0 && k == "buttons" {
			continue
		}
		if (depth <= 1) && (k == "add" || k == "remove") {
			continue
		}
		switch v := f.Val.(type) {
		case Func:
			return true
		case *Table:
			if hasOtherFunc(v, depth+1) {
				return true
			}
		}
	}
	return false
}

// tableToGo converts a parsed table into plain Go values (for JSON).
// Functions and unparsed expressions are dropped.
func tableToGo(t *Table) interface{} {
	isArr := len(t.Fields) > 0
	for _, f := range t.Fields {
		if f.Key != nil {
			isArr = false
			break
		}
	}
	if isArr {
		var arr []interface{}
		for _, f := range t.Fields {
			if v, ok := plainValue(f.Val); ok {
				arr = append(arr, v)
			}
		}
		return arr
	}
	m := map[string]interface{}{}
	for _, f := range t.Fields {
		var k string
		switch kk := f.Key.(type) {
		case string:
			k = kk
		case float64:
			k = strconv.FormatFloat(kk, 'f', -1, 64)
		default:
			continue
		}
		if v, ok := plainValue(f.Val); ok {
			m[k] = v
		}
	}
	return m
}

func plainValue(v interface{}) (interface{}, bool) {
	switch x := v.(type) {
	case string, float64, bool:
		return x, true
	case *Table:
		return tableToGo(x), true
	}
	return nil, false
}

// luaValue renders a parsed value back as Lua source.
func luaValue(v interface{}, indent int) string {
	switch x := v.(type) {
	case string:
		return luaStr(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case Expr:
		return string(x)
	case Func:
		return x.Src
	case *Table:
		var parts []string
		for _, f := range x.Fields {
			val := luaValue(f.Val, indent+1)
			switch k := f.Key.(type) {
			case string:
				if luaIdent.MatchString(k) {
					parts = append(parts, k+" = "+val)
				} else {
					parts = append(parts, "["+luaStr(k)+"] = "+val)
				}
			case float64:
				parts = append(parts, "["+strconv.FormatFloat(k, 'f', -1, 64)+"] = "+val)
			default:
				parts = append(parts, val)
			}
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case map[string]interface{}:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			kk := k
			if !luaIdent.MatchString(k) {
				kk = "[" + luaStr(k) + "]"
			}
			parts = append(parts, kk+" = "+luaValue(x[k], indent+1))
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	case []interface{}:
		var parts []string
		for _, e := range x {
			parts = append(parts, luaValue(e, indent+1))
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	}
	return "nil"
}

func hasFunc(t *Table, depth int) bool {
	if depth > 6 {
		return false
	}
	for _, f := range t.Fields {
		switch v := f.Val.(type) {
		case Func:
			return true
		case *Table:
			if hasFunc(v, depth+1) {
				return true
			}
		}
	}
	return false
}

var nameClean = regexp.MustCompile(`[^a-z0-9_\-]+`)

func cleanName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	return nameClean.ReplaceAllString(s, "")
}

func finishItem(it *Item, opt Options) {
	it.Name = cleanName(it.Name)
	if it.Image == "" {
		it.Image = it.Name + ".png"
	}
	if opt.WebpImages {
		img := it.Image
		if e := filepath.Ext(img); e != "" {
			img = strings.TrimSuffix(img, e)
		}
		it.Image = img + ".webp"
	}
}

func mergeInto(dst, src *Item) {
	if dst.Label == "" || dst.Label == dst.Name {
		if src.Label != "" {
			dst.Label = src.Label
		}
	}
	if dst.Weight == 0 {
		dst.Weight = src.Weight
	}
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if dst.AmmoType == "" {
		dst.AmmoType = src.AmmoType
	}
	if dst.WeaponType == "" {
		dst.WeaponType = src.WeaponType
	}
	if dst.Decay == 0 {
		dst.Decay = src.Decay
	}
	if dst.Type == "item" && src.Type != "item" {
		dst.Type = src.Type
	}
	dst.Unique = dst.Unique || src.Unique
	dst.Useable = dst.Useable || src.Useable
	dst.ShouldClose = dst.ShouldClose || src.ShouldClose
	dst.hadFunctions = dst.hadFunctions || src.hadFunctions
	if len(dst.buttons) == 0 {
		dst.buttons = src.buttons
	}
	if dst.ammoItem == "" {
		dst.ammoItem = src.ammoItem
	}
	if dst.addFn == "" {
		dst.addFn = src.addFn
	}
	if dst.removeFn == "" {
		dst.removeFn = src.removeFn
	}
	if len(dst.exports) == 0 {
		dst.exports = src.exports
	}
	if dst.Metadata == nil {
		dst.Metadata = src.Metadata
	}
}

// ---- JSON input (ox/qb style objects, arrays of items, or tgiann json)

func readJSON(src string) ([]*Item, error) {
	src = strings.TrimPrefix(src, "\xEF\xBB\xBF")
	dec := json.NewDecoder(strings.NewReader(src))
	dec.UseNumber()
	var v interface{}
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	t, ok := jsonToLua(v).(*Table)
	if !ok {
		return nil, fmt.Errorf("JSON is not an object or array")
	}
	if looksLikeItem(t) && t.Str("name") != "" {
		return []*Item{tableToItem(t.Str("name"), t, "")}, nil
	}
	return dedupe(collectItems(t, "", 0)), nil
}

func jsonToLua(v interface{}) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t := &Table{}
		for _, k := range keys {
			t.Fields = append(t.Fields, Field{Key: k, Val: jsonToLua(x[k])})
		}
		return t
	case []interface{}:
		t := &Table{}
		for _, e := range x {
			t.Fields = append(t.Fields, Field{Key: nil, Val: jsonToLua(e)})
		}
		return t
	case json.Number:
		f, _ := x.Float64()
		return f
	}
	return v
}

// ---- ESX SQL input: INSERT INTO `items` (`name`, `label`, `weight`, ...) VALUES (...), (...);

var insertRe = regexp.MustCompile("(?is)insert\\s+(?:ignore\\s+)?into\\s+[`\"]?(\\w+)[`\"]?\\s*\\(([^)]*)\\)\\s*values\\s*")

func readSQL(src string) ([]*Item, error) {
	var items []*Item
	locs := insertRe.FindAllStringSubmatchIndex(src, -1)
	for _, loc := range locs {
		table := strings.ToLower(src[loc[2]:loc[3]])
		if table != "items" && !strings.Contains(table, "item") {
			continue
		}
		var cols []string
		for _, c := range strings.Split(src[loc[4]:loc[5]], ",") {
			cols = append(cols, strings.ToLower(strings.Trim(strings.TrimSpace(c), "`\"'")))
		}
		rows, _ := parseSQLTuples(src[loc[1]:])
		for _, row := range rows {
			t := &Table{}
			for i, c := range cols {
				if i < len(row) {
					t.Fields = append(t.Fields, Field{Key: c, Val: row[i]})
				}
			}
			name := t.Str("name")
			if name == "" {
				continue
			}
			it := tableToItem(name, t, "")
			// ESX weights are in kg; tgiann uses grams
			if w, ok := t.Num("weight"); ok && w < 100 {
				it.Weight = int(math.Round(w * 1000))
			}
			items = append(items, it)
		}
	}
	if len(locs) == 0 {
		return nil, fmt.Errorf("no INSERT INTO statements found")
	}
	return items, nil
}

// parseSQLTuples reads (..),(..); and returns the values of each tuple.
func parseSQLTuples(s string) ([][]interface{}, int) {
	var rows [][]interface{}
	i := 0
	n := len(s)
	skipWS := func() {
		for i < n && strings.ContainsRune(" \t\r\n", rune(s[i])) {
			i++
		}
	}
	for {
		skipWS()
		if i >= n || s[i] != '(' {
			break
		}
		i++
		var row []interface{}
		for {
			skipWS()
			if i >= n {
				return rows, i
			}
			if s[i] == ')' {
				i++
				break
			}
			if s[i] == ',' {
				i++
				continue
			}
			if s[i] == '\'' || s[i] == '"' {
				q := s[i]
				i++
				var sb strings.Builder
				for i < n {
					if s[i] == '\\' && i+1 < n {
						sb.WriteByte(s[i+1])
						i += 2
						continue
					}
					if s[i] == q {
						if i+1 < n && s[i+1] == q {
							sb.WriteByte(q)
							i += 2
							continue
						}
						i++
						break
					}
					sb.WriteByte(s[i])
					i++
				}
				row = append(row, sb.String())
				continue
			}
			j := i
			for j < n && s[j] != ',' && s[j] != ')' {
				j++
			}
			raw := strings.TrimSpace(s[i:j])
			i = j
			if strings.EqualFold(raw, "null") {
				row = append(row, nil)
			} else if f, err := strconv.ParseFloat(raw, 64); err == nil {
				row = append(row, f)
			} else {
				row = append(row, raw)
			}
		}
		rows = append(rows, row)
		skipWS()
		if i < n && s[i] == ',' {
			i++
			continue
		}
		break
	}
	return rows, i
}

// ---------------------------------------------------------------- output

func (r *Result) Sorted() []*Item {
	out := make([]*Item, 0, len(r.Items))
	for _, it := range r.Items {
		out = append(out, it)
	}
	order := map[string]int{"item": 0, "ammo": 1, "attachment": 2, "weapon": 3}
	sort.Slice(out, func(i, j int) bool {
		if order[out[i].Type] != order[out[j].Type] {
			return order[out[i].Type] < order[out[j].Type]
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Write saves the result. Returns a short summary.
func (r *Result) Write(path string, opt Options) (string, error) {
	if opt.Format == "lua" {
		return r.writeLua(path)
	}
	return r.writeJSON(path, opt)
}

func (r *Result) writeJSON(path string, opt Options) (string, error) {
	out := map[string]json.RawMessage{}
	kept := 0
	if opt.Merge {
		if data, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(data)) > 0 {
			data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
			var existing map[string]json.RawMessage
			if err := json.Unmarshal(data, &existing); err == nil {
				for k, v := range existing {
					out[k] = v
				}
				kept = len(existing)
			} else {
				var arr []map[string]json.RawMessage
				if err2 := json.Unmarshal(data, &arr); err2 != nil {
					return "", fmt.Errorf("existing file is not valid JSON, not merging: %v", err)
				}
				for _, e := range arr {
					var n string
					_ = json.Unmarshal(e["name"], &n)
					if n != "" {
						b, _ := json.Marshal(e)
						out[n] = b
					}
				}
				kept = len(out)
			}
			if err := os.WriteFile(path+".bak", data, 0644); err != nil {
				return "", fmt.Errorf("could not write backup: %v", err)
			}
		}
	}
	added, skipped := 0, 0
	for _, it := range r.Sorted() {
		if _, exists := out[it.Name]; exists {
			skipped++
			continue
		}
		b, err := marshalNoEscape(it)
		if err != nil {
			return "", err
		}
		out[it.Name] = b
		added++
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "    ")
	if err := enc.Encode(out); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("Saved %d items to %s", added, path)
	if kept > 0 {
		msg += fmt.Sprintf(" (kept %d existing, skipped %d already present, backup saved as %s.bak)", kept, skipped, filepath.Base(path))
	}
	return msg, nil
}

func marshalNoEscape(v interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

var luaIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func luaStr(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", ``)
	return "'" + r.Replace(s) + "'"
}

func (r *Result) writeLua(path string) (string, error) {
	var sb strings.Builder
	sb.WriteString("-- Generated by TGIANN Item Converter\n")
	sb.WriteString("-- Paste the entries into your tgiann-inventory item list (items/items.lua, items/weapons.lua)\n")
	sb.WriteString("-- or import this file with /invadmin > Items > Import.\n\n")
	section := ""
	titles := map[string]string{"item": "Items", "ammo": "Ammo", "attachment": "Weapon attachments", "weapon": "Weapons"}
	for _, it := range r.Sorted() {
		if it.Type != section {
			section = it.Type
			sb.WriteString("\n    -- " + titles[section] + "\n")
		}
		key := it.Name
		if !luaIdent.MatchString(key) {
			key = "[" + luaStr(key) + "]"
		}
		fmt.Fprintf(&sb, "    %s = { name = %s, label = %s, weight = %d, type = %s, image = %s, unique = %t, useable = %t, shouldClose = %t, description = %s",
			key, luaStr(it.Name), luaStr(it.Label), it.Weight, luaStr(it.Type), luaStr(it.Image), it.Unique, it.Useable, it.ShouldClose, luaStr(it.Description))
		if it.AmmoType != "" {
			fmt.Fprintf(&sb, ", ammotype = %s", luaStr(it.AmmoType))
		}
		if it.WeaponType != "" {
			fmt.Fprintf(&sb, ", weapontype = %s", luaStr(it.WeaponType))
		}
		if it.Decay > 0 {
			fmt.Fprintf(&sb, ", decay = %d", it.Decay)
		}
		if len(it.Metadata) > 0 {
			fmt.Fprintf(&sb, ", metadata = %s", luaValue(it.Metadata, 1))
		}
		sb.WriteString(" },\n")
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0644); err != nil {
		return "", err
	}
	return fmt.Sprintf("Saved %d items to %s", len(r.Items), path), nil
}

// qb-core's weapons.lua also lists death causes; these are not inventory items.
var notAnItem = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`unarmed animal cougar barbed_wire bleeding drowning drowning_in_vehicle
		electric_fence exhaustion explosion fall fire heli_crash hit_by_water_cannon rammed_by_car run_over_by_car
		airstrike_rocket passenger_rocket vehicle_rocket`) {
		notAnItem["weapon_"+n] = true
	}
}
