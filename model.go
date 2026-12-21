package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
	w "github.com/tobischo/gokeepasslib/v3/wrappers"
)

//go:embed demo.kdbx
var demoKdbx []byte

// Colors in the order KeeWeb lists them, with the background value it writes to the file.
var colorNames = []string{"yellow", "green", "red", "orange", "blue", "violet"}

var colorBg = map[string]string{
	"yellow": "FFFF88", "green": "88FF88", "red": "FF8888",
	"orange": "FFCC88", "blue": "8888FF", "violet": "FF88FF",
}

var colorFg = map[string]string{
	"yellow": "FFFF00", "green": "00FF00", "red": "FF0000",
	"orange": "FF8800", "blue": "0000FF", "violet": "FF00FF",
}

var builtinKeys = map[string]bool{
	"Title": true, "UserName": true, "Password": true, "URL": true, "Notes": true,
	"TOTP Seed": true, "TOTP Settings": true, "_etm_template_uuid": true,
}

// Field is a custom string field of an entry.
type Field struct {
	Key       string
	Value     string
	Protected bool
}

// Entry is one password record.
type Entry struct {
	raw      gokeepasslib.Entry
	uuid     gokeepasslib.UUID
	Vault    *Vault
	Group    *Group
	Title    string
	User     string
	Password string
	URL      string
	Notes    string
	Tags     []string
	Color    string
	IconID   int
	Created  time.Time
	Updated  time.Time
	Expires  bool
	Expiry   time.Time
	Custom   []Field
	History  int
	Attach   []Attachment
	NewEntry bool
	// IgnoreIssues hides the password warnings of this entry. KeeWeb keeps it in the custom data as IgnorePwIssues.
	IgnoreIssues bool
	// snap is the state when the entry was loaded or last saved, which history keeps when the entry is first changed.
	snap       *entryState
	histPushed bool
}

func (e *Entry) ID() string { return fmt.Sprintf("%x", e.uuid[:]) }

func (e *Entry) Expired() bool { return e.Expires && !e.Expiry.After(time.Now()) }

// Attachment is a file attached to an entry. Its bytes stay in memory.
type Attachment struct {
	Name string
	Data []byte
}

// Group is a folder of entries.
type Group struct {
	raw      gokeepasslib.Group
	uuid     gokeepasslib.UUID
	Vault    *Vault
	Parent   *Group
	Name     string
	IconID   int
	Groups   []*Group
	Entries  []*Entry
	Trash    bool
	Created  time.Time
	Modified time.Time
	Expanded bool
	// Searching is the setting "Enable searching entries in this group". nil means that the group takes the one of its
	// parent, which is how KeeWeb keeps it.
	Searching *bool
}

func (g *Group) ID() string { return fmt.Sprintf("%x", g.uuid[:]) }

// Vault is one open database.
type Vault struct {
	Name     string
	Path     string
	Demo     bool
	Created  bool
	Modified bool
	Active   bool
	Password string
	KeyFile  []byte
	KeyName  string
	Root     *Group
	Trash    *Group
	Remote   *WebDAV
	Rev      string
	syncing  bool
	syncGen  int
	// syncErr is the error of the last sync with the server, shown in the footer.
	syncErr  string
	storeGen int
	// changeGen counts the changes, to tell whether a save carried the latest one.
	changeGen int
	// SyncedAt is when the file was last synced with a server.
	SyncedAt time.Time
	// OnModified is called after every change, to save on every change when the user asked for it.
	OnModified func()
	db         *gokeepasslib.Database
	deleted    map[gokeepasslib.UUID]time.Time
}

func credentials(password string, key []byte) (*gokeepasslib.DBCredentials, error) {
	switch {
	case len(key) > 0 && password != "":
		return gokeepasslib.NewPasswordAndKeyDataCredentials(password, key)
	case len(key) > 0:
		return gokeepasslib.NewKeyDataCredentials(key)
	default:
		return gokeepasslib.NewPasswordCredentials(password), nil
	}
}

// OpenVault decrypts a KDBX file.
func OpenVault(name, path string, data []byte, password string, key []byte) (*Vault, error) {
	creds, err := credentials(password, key)
	if err != nil {
		return nil, err
	}
	db := gokeepasslib.NewDatabase()
	db.Credentials = creds
	if err := gokeepasslib.NewDecoder(bytes.NewReader(data)).Decode(db); err != nil {
		return nil, err
	}
	if err := db.UnlockProtectedEntries(); err != nil {
		return nil, err
	}
	if db.Content == nil || db.Content.Root == nil || len(db.Content.Root.Groups) == 0 {
		return nil, errors.New("the file has no groups")
	}
	v := &Vault{Name: name, Path: path, Active: true, Password: password, KeyFile: key, db: db}
	v.readModel()
	v.readDeleted()
	return v, nil
}

// OpenDemo opens the demo database that ships with KeeWeb.
func OpenDemo() (*Vault, error) {
	v, err := OpenVault("Demo", "", demoKdbx, "demo", nil)
	if err != nil {
		return nil, err
	}
	v.Demo = true
	return v, nil
}

// NewVault creates an empty database with an empty master password, as KeeWeb does.
func NewVault(name string) *Vault {
	db := gokeepasslib.NewDatabase(gokeepasslib.WithDatabaseKDBXVersion4())
	db.Credentials = gokeepasslib.NewPasswordCredentials("")
	root := gokeepasslib.NewGroup()
	root.Name = name
	root.IconID = 48
	db.Content.Meta.DatabaseName = name
	db.Content.Meta.RecycleBinEnabled = w.NewBoolWrapper(true)
	db.Content.Root = &gokeepasslib.RootData{Groups: []gokeepasslib.Group{root}}
	v := &Vault{Name: name, Created: true, Modified: false, Active: true, db: db}
	v.readModel()
	v.readDeleted()
	return v
}

func timeOf(t *w.TimeWrapper) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.Time
}

func (v *Vault) readModel() {
	rootRaw := v.db.Content.Root.Groups[0]
	v.Root = v.readGroup(rootRaw, nil)
	v.Root.Expanded = true
	v.Trash = nil
	if v.db.Content.Meta != nil && v.db.Content.Meta.RecycleBinEnabled.Bool && !v.db.Content.Meta.RecycleBinUUID.IsZero() {
		v.Trash = v.findGroup(v.Root, v.db.Content.Meta.RecycleBinUUID)
		if v.Trash != nil {
			v.Trash.Trash = true
			markTrash(v.Trash)
		}
	}
}

func markTrash(g *Group) {
	g.Trash = true
	for _, c := range g.Groups {
		markTrash(c)
	}
}

func (v *Vault) findGroup(g *Group, id gokeepasslib.UUID) *Group {
	if g.uuid.Compare(id) {
		return g
	}
	for _, c := range g.Groups {
		if f := v.findGroup(c, id); f != nil {
			return f
		}
	}
	return nil
}

func (v *Vault) readGroup(raw gokeepasslib.Group, parent *Group) *Group {
	g := &Group{raw: raw, uuid: raw.UUID, Vault: v, Parent: parent, Name: raw.Name, IconID: int(raw.IconID),
		Created: timeOf(raw.Times.CreationTime), Modified: timeOf(raw.Times.LastModificationTime), Expanded: raw.IsExpanded.Bool,
	}
	if raw.EnableSearching.Valid {
		on := raw.EnableSearching.Bool
		g.Searching = &on
	}
	for i := range raw.Entries {
		g.Entries = append(g.Entries, v.readEntry(raw.Entries[i], g))
	}
	for i := range raw.Groups {
		g.Groups = append(g.Groups, v.readGroup(raw.Groups[i], g))
	}
	return g
}

func (v *Vault) readEntry(raw gokeepasslib.Entry, g *Group) *Entry {
	e := &Entry{raw: raw, uuid: raw.UUID, Vault: v, Group: g, IconID: int(raw.IconID),
		Title: raw.GetContent("Title"), User: raw.GetContent("UserName"), Password: raw.GetPassword(),
		URL: raw.GetContent("URL"), Notes: raw.GetContent("Notes"),
		Created: timeOf(raw.Times.CreationTime), Updated: timeOf(raw.Times.LastModificationTime),
		Expires: raw.Times.Expires.Bool, Expiry: timeOf(raw.Times.ExpiryTime),
		History: historyCount(raw)}
	for i := range raw.Binaries {
		if bin := raw.Binaries[i].Find(v.db); bin != nil {
			if data, err := bin.GetContentBytes(); err == nil {
				e.Attach = append(e.Attach, Attachment{Name: raw.Binaries[i].Name, Data: data})
			}
		}
	}
	for _, t := range strings.FieldsFunc(raw.Tags, func(r rune) bool { return r == ',' || r == ';' }) {
		if t = strings.TrimSpace(t); t != "" {
			e.Tags = append(e.Tags, t)
		}
	}
	e.Color = colorFromEntry(raw)
	for _, cd := range raw.CustomData {
		if cd.Key == "IgnorePwIssues" {
			e.IgnoreIssues = true
		}
	}
	for _, kv := range raw.Values {
		if !builtinKeys[kv.Key] {
			e.Custom = append(e.Custom, Field{Key: kv.Key, Value: kv.Value.Content, Protected: kv.Value.Protected.Bool})
		}
	}
	e.captureState()
	return e
}

// colorFromEntry picks the named color that KeeWeb would: the nearest hue of the background color, or of the text
// color when there is no background. Grays have no color.
func colorFromEntry(raw gokeepasslib.Entry) string {
	if c := nearestColor(raw.BackgroundColor); c != "" {
		return c
	}
	return nearestColor(raw.ForegroundColor)
}

func hueOf(hex string) (float64, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return 0, false
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	r, g, b := float64(n>>16&255)/255, float64(n>>8&255)/255, float64(n&255)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	if hi == lo {
		return 0, false
	}
	d := hi - lo
	var h float64
	switch hi {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, true
}

func nearestColor(hex string) string {
	h, ok := hueOf(hex)
	if !ok {
		return ""
	}
	best, bestD := "", math.MaxFloat64
	for _, name := range colorNames {
		kh, _ := hueOf(colorFg[name])
		if d := math.Abs(h - kh); d < bestD {
			best, bestD = name, d
		}
	}
	return best
}

// AllEntries returns every entry of the vault, trash included.
func (v *Vault) AllEntries() []*Entry {
	var out []*Entry
	var walk func(g *Group)
	walk = func(g *Group) {
		out = append(out, g.Entries...)
		for _, c := range g.Groups {
			walk(c)
		}
	}
	walk(v.Root)
	return out
}

// Tags returns the sorted tags used by entries outside the trash.
func (v *Vault) Tags() []string {
	seen := map[string]bool{}
	for _, e := range v.AllEntries() {
		if e.Group.Trash {
			continue
		}
		for _, t := range e.Tags {
			seen[t] = true
		}
	}
	var out []string
	for t := range seen {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func (v *Vault) setModified() {
	v.Modified = true
	v.changeGen++
	if v.OnModified != nil {
		v.OnModified()
	}
}

// AddEntry creates an entry in g.
func (v *Vault) AddEntry(g *Group, tag string) *Entry {
	raw := gokeepasslib.NewEntry()
	now := time.Now()
	e := &Entry{raw: raw, uuid: raw.UUID, Vault: v, Group: g, Created: now, Updated: now, NewEntry: true, User: v.DefaultUser()}
	if tag != "" {
		e.Tags = []string{tag}
	}
	g.Entries = append(g.Entries, e)
	v.setModified()
	return e
}

// Title is the name that the menu and the details show: the top group has the name of the file, like in KeeWeb.
func (g *Group) Title() string {
	if g.Parent == nil && g.Vault != nil && g.Vault.Name != "" {
		return g.Vault.Name
	}
	return g.Name
}

// AddGroup creates a sub group of parent.
func (v *Vault) AddGroup(parent *Group, name string) *Group {
	raw := gokeepasslib.NewGroup()
	raw.Name = name
	raw.IconID = 48
	g := &Group{raw: raw, uuid: raw.UUID, Vault: v, Parent: parent, Name: name, IconID: 48, Created: time.Now(), Modified: time.Now(), Expanded: true, Trash: parent.Trash}
	parent.Groups = append(parent.Groups, g)
	v.setModified()
	return g
}

func (v *Vault) ensureTrash() *Group {
	if v.Trash != nil {
		return v.Trash
	}
	g := v.AddGroup(v.Root, "Recycle Bin")
	g.IconID = 43
	g.Trash = true
	v.Trash = g
	if v.db.Content.Meta != nil {
		v.db.Content.Meta.RecycleBinEnabled = w.NewBoolWrapper(true)
		v.db.Content.Meta.RecycleBinUUID = g.uuid
	}
	return g
}

// keyLabel names the key file of the vault in Settings.
func (v *Vault) keyLabel() string {
	if v.KeyName != "" {
		return v.KeyName
	}
	return "Key file"
}

// TrashEnabled tells whether deleted entries go to the recycle bin, which is a setting of the file.
func (v *Vault) TrashEnabled() bool {
	return v.db.Content.Meta != nil && v.db.Content.Meta.RecycleBinEnabled.Bool
}

// SetTrashEnabled turns the recycle bin of the file on or off.
func (v *Vault) SetTrashEnabled(on bool) {
	if v.db.Content.Meta == nil {
		return
	}
	v.db.Content.Meta.RecycleBinEnabled = w.NewBoolWrapper(on)
	v.setModified()
}

// DefaultUser is the user name that new entries of the file start with.
func (v *Vault) DefaultUser() string {
	if v.db.Content.Meta == nil {
		return ""
	}
	return v.db.Content.Meta.DefaultUserName
}

// SetDefaultUser sets the user name that new entries of the file start with.
func (v *Vault) SetDefaultUser(name string) {
	if v.db.Content.Meta == nil || v.db.Content.Meta.DefaultUserName == name {
		return
	}
	v.db.Content.Meta.DefaultUserName = name
	v.setModified()
}

// Delete moves an entry to the trash, or removes it for good when it is already there or the file has no recycle bin.
func (v *Vault) Delete(e *Entry) {
	if e.Group.Trash || !v.TrashEnabled() {
		v.Remove(e)
		return
	}
	removeEntry(e)
	t := v.ensureTrash()
	e.Group = t
	e.Updated = time.Now()
	t.Entries = append(t.Entries, e)
	v.setModified()
}

// Remove deletes an entry for good and remembers it, so that a merge does not bring it back.
func (v *Vault) Remove(e *Entry) {
	removeEntry(e)
	v.forget(e.uuid)
	v.setModified()
}

func (v *Vault) forgetGroup(g *Group) {
	v.forget(g.uuid)
	for _, e := range g.Entries {
		v.forget(e.uuid)
	}
	for _, c := range g.Groups {
		v.forgetGroup(c)
	}
}

func (v *Vault) forgetGroupIDs(g *Group) {
	v.forget(g.uuid)
	for _, c := range g.Groups {
		v.forgetGroupIDs(c)
	}
}

// EmptyTrash removes everything from the trash.
func (v *Vault) EmptyTrash() {
	if v.Trash == nil {
		return
	}
	for _, e := range v.Trash.Entries {
		v.forget(e.uuid)
	}
	for _, c := range v.Trash.Groups {
		v.forgetGroup(c)
	}
	v.Trash.Entries = nil
	v.Trash.Groups = nil
	v.setModified()
}

func (e *Entry) setValue(raw *gokeepasslib.Entry, key, val string, protect bool) {
	for i := range raw.Values {
		if raw.Values[i].Key == key {
			raw.Values[i].Value.Content = val
			if protect {
				raw.Values[i].Value.Protected = w.NewBoolWrapper(true)
			}
			return
		}
	}
	v := gokeepasslib.V{Content: val}
	if protect {
		v.Protected = w.NewBoolWrapper(true)
	}
	raw.Values = append(raw.Values, gokeepasslib.ValueData{Key: key, Value: v})
}

func (e *Entry) build() gokeepasslib.Entry {
	raw := e.raw.Clone()
	raw.UUID = e.uuid
	e.setValue(&raw, "Title", e.Title, false)
	e.setValue(&raw, "UserName", e.User, false)
	e.setValue(&raw, "Password", e.Password, true)
	e.setValue(&raw, "URL", e.URL, false)
	e.setValue(&raw, "Notes", e.Notes, false)
	keep := raw.Values[:0:0]
	for _, kv := range raw.Values {
		if builtinKeys[kv.Key] {
			keep = append(keep, kv)
		}
	}
	for _, f := range e.Custom {
		v := gokeepasslib.V{Content: f.Value}
		if f.Protected {
			v.Protected = w.NewBoolWrapper(true)
		}
		keep = append(keep, gokeepasslib.ValueData{Key: f.Key, Value: v})
	}
	raw.Values = keep
	var data []gokeepasslib.CustomData
	for _, cd := range raw.CustomData {
		if cd.Key != "IgnorePwIssues" {
			data = append(data, cd)
		}
	}
	if e.IgnoreIssues {
		data = append(data, gokeepasslib.CustomData{Key: "IgnorePwIssues", Value: "1"})
	}
	raw.CustomData = data
	raw.Binaries = nil
	for _, att := range e.Attach {
		bin := e.Vault.db.AddBinary(att.Data)
		raw.Binaries = append(raw.Binaries, bin.CreateReference(att.Name))
	}
	raw.Tags = strings.Join(e.Tags, ";")
	raw.IconID = int64(e.IconID)
	// Colors that were not changed keep the exact value of the file.
	if e.Color != colorFromEntry(e.raw) {
		raw.ForegroundColor, raw.BackgroundColor = "", ""
		if e.Color != "" {
			raw.BackgroundColor = "#" + colorBg[e.Color]
		}
	}
	mod := w.Now()
	mod.Time = e.Updated
	raw.Times.LastModificationTime = &mod
	raw.Times.Expires = w.NewBoolWrapper(e.Expires)
	if e.Expires {
		t := w.Now()
		t.Time = e.Expiry
		raw.Times.ExpiryTime = &t
	}
	return raw
}

func (g *Group) build() gokeepasslib.Group {
	out := gokeepasslib.NewGroup()
	out.UUID = g.uuid
	out.Name = g.Name
	out.Notes = g.raw.Notes
	out.IconID = int64(g.IconID)
	out.CustomIconUUID = g.raw.CustomIconUUID
	out.Times = g.raw.Times
	gm := w.Now()
	gm.Time = g.Modified
	out.Times.LastModificationTime = &gm
	out.IsExpanded = w.NewBoolWrapper(g.Expanded)
	out.DefaultAutoTypeSequence = g.raw.DefaultAutoTypeSequence
	out.EnableAutoType = g.raw.EnableAutoType
	out.EnableSearching = w.NullableBoolWrapper{}
	if g.Searching != nil {
		out.EnableSearching = w.NewNullableBoolWrapper(*g.Searching)
	}
	out.LastTopVisibleEntry = g.raw.LastTopVisibleEntry
	out.CustomData = g.raw.CustomData
	for _, e := range g.Entries {
		out.Entries = append(out.Entries, e.build())
	}
	for _, c := range g.Groups {
		out.Groups = append(out.Groups, c.build())
	}
	return out
}

// Encode serializes the vault to KDBX bytes.
func (v *Vault) Encode() ([]byte, error) {
	creds, err := credentials(v.Password, v.KeyFile)
	if err != nil {
		return nil, err
	}
	v.db.Credentials = creds
	original := v.db.Content.Root
	v.db.Content.Root = &gokeepasslib.RootData{
		Groups:         []gokeepasslib.Group{v.Root.build()},
		DeletedObjects: v.deletedObjects(),
	}
	if v.db.Content.Meta != nil {
		v.db.Content.Meta.DatabaseName = v.Root.Name
	}
	defer func() { v.db.Content.Root = original }()
	if err := v.db.LockProtectedEntries(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := gokeepasslib.NewEncoder(&buf).Encode(v.db); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Menu filters.
const (
	filterAll = iota
	filterColor
	filterTag
	filterGroup
	filterTrash
)

// Filter selects what the list shows.
type Filter struct {
	Kind  int
	Color string // "*" for any color
	Tag   string
	Group *Group
	Vault *Vault
}

// Matches reports whether an entry passes the menu filter.
func (f Filter) Matches(e *Entry) bool {
	switch f.Kind {
	case filterAll:
		return !e.Group.Trash
	case filterColor:
		if e.Group.Trash {
			return false
		}
		return (f.Color == "*" && e.Color != "") || e.Color == f.Color
	case filterTag:
		if e.Group.Trash {
			return false
		}
		for _, t := range e.Tags {
			if strings.EqualFold(t, f.Tag) {
				return true
			}
		}
		return false
	case filterGroup:
		for g := e.Group; g != nil; g = g.Parent {
			if g == f.Group {
				return true
			}
		}
		return false
	case filterTrash:
		return e.Group.Trash
	}
	return false
}

// SearchOptions mirror the advanced search checkboxes of KeeWeb.
type SearchOptions struct {
	Advanced                                bool
	Title, User, URL, Notes, Other, Protect bool
	Pass, History, Case, Regex, Exact       bool
}

func defaultSearch() SearchOptions {
	return SearchOptions{Title: true, User: true, URL: true, Notes: true, Other: true}
}

func (o SearchOptions) match(e *Entry, query string) bool {
	if query == "" {
		return true
	}
	cmp := func(s string) bool {
		if o.Regex {
			pattern := query
			if !o.Case {
				pattern = "(?i)" + pattern
			}
			re, err := compileRegex(pattern)
			return err == nil && re.MatchString(s)
		}
		if !o.Case {
			s, query := strings.ToLower(s), strings.ToLower(query)
			if o.Exact {
				return strings.Contains(s, query)
			}
			return containsAll(s, query)
		}
		if o.Exact {
			return strings.Contains(s, query)
		}
		return containsAll(s, query)
	}
	var parts []string
	if o.Title {
		parts = append(parts, e.Title)
	}
	if o.User {
		parts = append(parts, e.User)
	}
	if o.URL {
		parts = append(parts, e.URL)
	}
	if o.Notes {
		parts = append(parts, e.Notes)
	}
	if o.Pass {
		parts = append(parts, e.Password)
	}
	for _, f := range e.Custom {
		if (f.Protected && o.Protect) || (!f.Protected && o.Other) {
			parts = append(parts, f.Value)
		}
	}
	if o.Other {
		parts = append(parts, e.Tags...)
	}
	return cmp(strings.Join(parts, "\n"))
}

func containsAll(s, query string) bool {
	for _, word := range strings.Fields(query) {
		if !strings.Contains(s, word) {
			return false
		}
	}
	return true
}

// Sort orders in the same wording as the KeeWeb sort menu.
type SortOption struct {
	Value string
	Label string
}

var sortOptions = []SortOption{
	{"title", "Title A → Z"}, {"-title", "Title Z → A"},
	{"website", "Website A → Z"}, {"-website", "Website Z → A"},
	{"user", "User A → Z"}, {"-user", "User Z → A"},
	{"created", "Created Old → New"}, {"-created", "Created New → Old"},
	{"updated", "Updated Old → New"}, {"-updated", "Updated New → Old"},
	{"-attachments", "Attachments"}, {"-rank", "Auto"},
}

// stringRank is how well a value matches the search, like Ranking.getStringRank of KeeWeb: 10 for the same text, 5
// when one starts with the other, 3 when one contains the other.
func stringRank(search, value string) int {
	search, value = strings.ToLower(search), strings.ToLower(value)
	if search == "" || value == "" {
		return 0
	}
	switch ix := strings.Index(search, value); {
	case ix == 0 && len(search) == len(value):
		return 10
	case ix == 0:
		return 5
	case ix > 0:
		return 3
	}
	switch ix := strings.Index(value, search); {
	case ix == 0:
		return 5
	case ix > 0:
		return 3
	}
	return 0
}

// rank is the relevance of an entry for a search, from the weights of the fields in KeeWeb.
func (e *Entry) rank(search string, protected bool) int {
	if search == "" {
		return 0
	}
	n := stringRank(search, e.Title)*10 + stringRank(search, e.URL)*8 + stringRank(search, e.User)*5 + stringRank(search, e.Notes)*2
	for _, f := range e.Custom {
		if f.Protected && !protected {
			continue
		}
		n += stringRank(search, f.Value) * 2
	}
	return n
}

// sortEntries orders the list. The Auto order puts the best match for the search first.
func sortEntries(list []*Entry, by string, search string, protected bool) {
	desc := strings.HasPrefix(by, "-")
	key := strings.TrimPrefix(by, "-")
	less := func(a, b *Entry) bool {
		switch key {
		case "title":
			return strings.ToLower(a.Title) < strings.ToLower(b.Title)
		case "website":
			return strings.ToLower(a.URL) < strings.ToLower(b.URL)
		case "user":
			return strings.ToLower(a.User) < strings.ToLower(b.User)
		case "created":
			return a.Created.Before(b.Created)
		case "updated":
			return a.Updated.Before(b.Updated)
		case "attachments":
			return len(a.Attach) < len(b.Attach)
		}
		return strings.ToLower(a.Title) < strings.ToLower(b.Title)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if key == "rank" {
			if ri, rj := list[i].rank(search, protected), list[j].rank(search, protected); ri != rj {
				return ri > rj
			}
			return strings.ToLower(list[i].Title) < strings.ToLower(list[j].Title)
		}
		if desc {
			return less(list[j], list[i])
		}
		return less(list[i], list[j])
	})
}

// historyCount counts the saved states, as the "records" field of KeeWeb does.
func historyCount(raw gokeepasslib.Entry) int {
	n := 0
	for _, h := range raw.Histories {
		n += len(h.Entries)
	}
	return n
}

// searchEnabled is what the checkbox of the group shows: the setting of the nearest group that has one, and on when
// none has.
func (g *Group) searchEnabled() bool {
	for x := g; x != nil; x = x.Parent {
		if x.Searching != nil {
			return *x.Searching
		}
	}
	return true
}

// setSearching sets the checkbox of the group. A value that the parent already gives is not written, so the group goes
// on taking the setting of its parent, as in KeeWeb.
func (g *Group) setSearching(on bool) {
	inherited := true
	if g.Parent != nil {
		inherited = g.Parent.searchEnabled()
	}
	if on == inherited {
		g.Searching = nil
		return
	}
	g.Searching = &on
}

// searchOff reports whether the entries of the group are left out of All Items, tags, colors and the search, because the
// group or one between it and top has the setting off. top is the group that is shown, which is always listed, or nil.
// The top group of a file has no such setting.
func (g *Group) searchOff(top *Group) bool {
	for x := g; x != nil && x != top && x.Parent != nil; x = x.Parent {
		if x.Searching != nil && !*x.Searching {
			return true
		}
	}
	return false
}
