package workbench

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"motty/internal/dbclient"
)

const kindDatabaseProfile = "database-profile"

// databaseRecordSyncCategory names the sync category of a shared database
// record; the shared switch reaches databases through this one call.
func databaseRecordSyncCategory(kind string) (syncCategory, bool) {
	if kind == kindDatabaseProfile {
		return syncCategoryDatabases, true
	}
	return "", false
}

// databaseSecretSyncCategory names the sync category of a database secret.
func databaseSecretSyncCategory(name string) (syncCategory, bool) {
	if strings.HasPrefix(name, "database:") {
		return syncCategoryDatabases, true
	}
	return "", false
}

type savedDatabaseProfile struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Kind                 string   `json:"kind"`
	Address              string   `json:"address,omitempty"`
	Host                 string   `json:"host,omitempty"`
	Port                 uint16   `json:"port,omitempty"`
	Database             string   `json:"database,omitempty"`
	Username             string   `json:"username,omitempty"`
	CredentialID         string   `json:"credential_id,omitempty"`
	HostID               string   `json:"host_id,omitempty"`
	JumpHostID           string   `json:"jump_host_id,omitempty"`
	TLS                  bool     `json:"tls,omitempty"`
	ServerName           string   `json:"server_name,omitempty"`
	ReadOnly             bool     `json:"read_only,omitempty"`
	ProductionProtection bool     `json:"production_protection,omitempty"`
	Groups               []string `json:"groups,omitempty"`
	Tags                 []string `json:"tags,omitempty"`
	Color                string   `json:"color,omitempty"`
	IconStyle            string   `json:"icon_style,omitempty"`
	Favorite             bool     `json:"favorite,omitempty"`
	LastOpenedAt         int64    `json:"last_opened_at,omitempty"`
}

type savedDatabaseHistoryEntry = databaseHistoryEntry

type savedDatabaseFavorite = databaseFavorite

type savedDatabaseQueryFolder = databaseQueryFolder

type savedDatabaseColumn struct {
	Name   string `json:"name"`
	Width  int    `json:"width,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Frozen bool   `json:"frozen,omitempty"`
}

type savedDatabaseColumnView struct {
	ProfileID    string                `json:"profile_id"`
	Database     string                `json:"database"`
	Table        string                `json:"table"`
	Columns      []savedDatabaseColumn `json:"columns"`
	NumberFormat string                `json:"number_format,omitempty"`
	DateFormat   string                `json:"date_format,omitempty"`
	UpdatedAt    int64                 `json:"updated_at"`
}

func databaseProfileRecordKey(fields map[string]json.RawMessage) string {
	return fieldText(fields, "id")
}

func databaseSecretName(id string) string { return "database:" + id + ":password" }

func freshDatabaseProfileID(taken func(string) bool) string {
	for {
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			panic("workbench: no randomness for a database profile id: " + err.Error())
		}
		if id := "database_" + hex.EncodeToString(random[:]); !taken(id) {
			return id
		}
	}
}

func (state *State) snapshotDatabase(saved *savedState) {
	saved.DatabaseProfiles = state.savedDatabaseProfiles()
	saved.DatabaseHistory = append([]savedDatabaseHistoryEntry(nil), state.database.history...)
	saved.DatabaseFavorites = append([]savedDatabaseFavorite(nil), state.database.favorites...)
	saved.DatabaseFolders = append([]savedDatabaseQueryFolder(nil), state.database.folders...)
	saved.DatabaseColumnViews = cloneSavedDatabaseColumnViews(state.database.columnViews)
	state.snapshotDatabaseTabs(saved)
}

// maxRestoredDatabaseTabs 限制一次恢复最多重开的标签数，避免状态文件要求无上限的窗口。
const maxRestoredDatabaseTabs = 32

// snapshotDatabaseTabs 记录打开中的数据库标签（按标签栏顺序）与前台标签，
// 只存配置 ID：恢复时按配置重开标签并立即拨号，与手动打开标签的语义一致。
func (state *State) snapshotDatabaseTabs(saved *savedState) {
	for _, window := range state.database.windows {
		if window == nil || !window.embedded || window.closed {
			continue
		}
		saved.DatabaseOpenTabs = append(saved.DatabaseOpenTabs, window.profile.ID)
		if state.activeSection == sectionDatabaseView && window.id == state.database.activeTab {
			saved.DatabaseActiveTab = window.profile.ID
		}
	}
}

// restoreDatabaseTabs 按上次打开的标签重开数据库标签，并立即自动拨号：
// 恢复后无需点一次「重新连接」就能看到数据；拨号失败走常规的
// 连接错误展示，用户仍可手动重连。
func (state *State) restoreDatabaseTabs(saved savedState) {
	restored := 0
	for _, id := range saved.DatabaseOpenTabs {
		if restored == maxRestoredDatabaseTabs {
			break
		}
		profile, ok := state.databaseProfileByID(id)
		if !ok || state.databaseOpenTabCountForProfile(id) > 0 {
			continue
		}
		window := state.newDatabaseWindow(profile)
		state.database.windows = append(state.database.windows, window)
		restored++
		window.connect()
		if id == saved.DatabaseActiveTab {
			state.database.activeTab = window.id
			state.setActiveSection(sectionDatabaseView)
		}
	}
	state.hostsPanel.stale = true
}

func (state *State) savedDatabaseProfiles() []savedDatabaseProfile {
	var saved []savedDatabaseProfile
	for _, entry := range state.database.profiles {
		record := savedDatabaseProfile{
			ID: entry.ID, Name: entry.Name, Kind: string(entry.Kind), Address: entry.Address,
			Database: entry.Database, Username: entry.Username, CredentialID: entry.CredentialID,
			HostID: entry.HostID, TLS: entry.TLS, ServerName: entry.ServerName,
			ReadOnly: entry.ReadOnly, ProductionProtection: entry.ProductionProtection,
			Groups: slices.Clone(entry.Groups), Tags: slices.Clone(entry.Tags),
			Color: entry.Color, IconStyle: entry.IconStyle,
			Favorite: entry.Favorite, LastOpenedAt: entry.LastOpenedAt,
		}
		if entry.Host != "" && entry.Port != 0 {
			record.Host, record.Port = entry.Host, entry.Port
		}
		if entry.JumpHostID != "" {
			record.JumpHostID = entry.JumpHostID
		}
		saved = append(saved, record)
	}
	return saved
}

func decodeDatabaseProfiles(saved []savedDatabaseProfile) []databaseProfile {
	var profiles []databaseProfile
	for _, entry := range saved {
		kind := dbclient.Kind(strings.ToLower(strings.TrimSpace(entry.Kind)))
		name := cleanSnippetText(entry.Name, maxDatabaseNameLength)
		address := strings.TrimSpace(entry.Address)
		if strings.TrimSpace(entry.Host) != "" && entry.Port != 0 {
			address = databaseAddressFor(strings.TrimSpace(entry.Host), entry.Port)
		}
		if entry.ID == "" || !validCatalogID(entry.ID) || name == "" || len(profiles) >= maxDatabaseProfiles ||
			(kind != dbclient.MySQL && kind != dbclient.Redis) || !validDatabaseAddress(address) ||
			len(entry.Username) > 255 || len(entry.ServerName) > 253 ||
			slices.ContainsFunc(profiles, func(have databaseProfile) bool { return have.ID == entry.ID }) {
			continue
		}
		if kind == dbclient.Redis && entry.Database != "" {
			number, err := strconv.Atoi(entry.Database)
			if err != nil || number < 0 {
				continue
			}
		}
		profile := databaseProfile{
			ID: entry.ID, Name: name, Kind: kind, Address: address, Database: strings.TrimSpace(entry.Database),
			Username: strings.TrimSpace(entry.Username), CredentialID: entry.CredentialID, HostID: entry.HostID,
			TLS: entry.TLS, ServerName: strings.TrimSpace(entry.ServerName),
			ReadOnly: entry.ReadOnly, ProductionProtection: entry.ProductionProtection,
			Groups: slices.Clone(entry.Groups), Tags: slices.Clone(entry.Tags),
			Color: entry.Color, IconStyle: entry.IconStyle,
			Favorite: entry.Favorite, LastOpenedAt: entry.LastOpenedAt,
		}
		if strings.TrimSpace(entry.Host) != "" && entry.Port != 0 {
			profile.Host, profile.Port = strings.TrimSpace(entry.Host), entry.Port
		}
		if strings.TrimSpace(entry.JumpHostID) != "" {
			profile.HostID, profile.JumpHostID = strings.TrimSpace(entry.JumpHostID), strings.TrimSpace(entry.JumpHostID)
		}
		profiles = append(profiles, profile)
	}
	return profiles
}

// sameDatabaseProfile reports whether two profiles hold the same connection.
// The organization arrays cannot take part in a struct comparison, so the fields
// are compared one by one and the slices with slices.Equal.
func sameDatabaseProfile(a, b databaseProfile) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Kind == b.Kind && a.Address == b.Address &&
		a.Host == b.Host && a.Port == b.Port && a.Database == b.Database && a.Username == b.Username &&
		a.CredentialID == b.CredentialID && a.HostID == b.HostID && a.JumpHostID == b.JumpHostID &&
		a.TLS == b.TLS && a.ServerName == b.ServerName && a.ReadOnly == b.ReadOnly &&
		a.ProductionProtection == b.ProductionProtection && a.Color == b.Color &&
		a.IconStyle == b.IconStyle && a.Favorite == b.Favorite && a.LastOpenedAt == b.LastOpenedAt &&
		slices.Equal(a.Groups, b.Groups) && slices.Equal(a.Tags, b.Tags)
}

func (state *State) restoreDatabaseProfiles(saved savedState) {
	profiles := decodeDatabaseProfiles(saved.DatabaseProfiles)
	for index := len(state.database.windows) - 1; index >= 0; index-- {
		window := state.database.windows[index]
		previous, hadPrevious := state.databaseProfileByID(window.profile.ID)
		currentIndex := slices.IndexFunc(profiles, func(entry databaseProfile) bool { return entry.ID == window.profile.ID })
		if !hadPrevious || currentIndex < 0 || !sameDatabaseProfile(previous, profiles[currentIndex]) {
			window.close()
		}
	}
	state.database.profiles = profiles
	state.databaseHostPageInit()
	state.restoreDatabaseColumnViews(saved.DatabaseColumnViews)
	state.database.library.selected = ""
}

func databaseHistoryID(profileID string, kind dbclient.Kind, statement string) string {
	sum := sha256.Sum256([]byte(profileID + "\x00" + string(kind) + "\x00" + statement))
	return "database_history_" + hex.EncodeToString(sum[:12])
}

func databaseFavoriteID(profileID string, kind dbclient.Kind, statement string) string {
	sum := sha256.Sum256([]byte(profileID + "\x00" + string(kind) + "\x00" + normalizeDatabaseHistoryStatement(statement)))
	return "database_favorite_" + hex.EncodeToString(sum[:12])
}

func freshDatabaseLibraryID(prefix string, taken func(string) bool) string {
	for {
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			panic("workbench: no randomness for a database library id: " + err.Error())
		}
		if id := prefix + hex.EncodeToString(random[:]); !taken(id) {
			return id
		}
	}
}

func (state *State) restoreDatabaseLibraryState(saved savedState) {
	state.restoreDatabaseLibrary(saved.DatabaseHistory, saved.DatabaseFavorites, saved.DatabaseFolders)
}

func (state *State) restoreDatabaseLibrary(history []savedDatabaseHistoryEntry, favorites []savedDatabaseFavorite, folders []savedDatabaseQueryFolder) {
	state.database.history = state.database.history[:0]
	seenHistory := make(map[string]bool)
	for _, entry := range history {
		value := databaseHistoryEntry(entry)
		statement := normalizeDatabaseHistoryStatement(cleanDatabaseStatement(value.Statement))
		kind := dbclient.Kind(value.Kind)
		if value.ProfileID == "" || statement == "" || value.At.IsZero() || kind != dbclient.MySQL && kind != dbclient.Redis || seenHistory[value.ID] {
			continue
		}
		value.ID = databaseHistoryID(value.ProfileID, kind, statement)
		if seenHistory[value.ID] {
			continue
		}
		value.Kind, value.Statement = string(kind), statement
		seenHistory[value.ID] = true
		state.database.history = append(state.database.history, value)
		if len(state.database.history) == databaseHistoryLimit {
			break
		}
	}
	state.database.folders = state.database.folders[:0]
	seenFolders := make(map[string]bool)
	for _, entry := range folders {
		value := databaseQueryFolder(entry)
		kind := dbclient.Kind(value.Kind)
		name := cleanDatabaseLibraryName(value.Name)
		global := databaseFolderGlobal(value)
		if !validCatalogID(value.ID) || (!global && value.ProfileID == "") || name == "" || kind != dbclient.MySQL && kind != dbclient.Redis || seenFolders[value.ID] {
			continue
		}
		if global {
			value.ProfileID = ""
			value.Scope = databaseLibraryScopeGlobal
		}
		if slices.ContainsFunc(state.database.folders, func(have databaseQueryFolder) bool {
			return databaseFolderProfileID(have) == databaseFolderProfileID(value) && have.Kind == value.Kind && databaseFolderGlobal(have) == global && strings.EqualFold(have.Name, name)
		}) {
			continue
		}
		value.Kind, value.Name = string(kind), name
		seenFolders[value.ID] = true
		state.database.folders = append(state.database.folders, value)
		if len(state.database.folders) == databaseFolderLimit {
			break
		}
	}
	state.database.favorites = state.database.favorites[:0]
	seenFavorites := make(map[string]bool)
	for _, entry := range favorites {
		value := databaseFavorite(entry)
		name := cleanDatabaseLibraryName(value.Name)
		kind := dbclient.Kind(value.Kind)
		global := databaseFavoriteGlobal(value)
		if (!global && value.ProfileID == "") || name == "" || strings.TrimSpace(value.Statement) == "" || len(value.Statement) > databaseStatementMaxBytes || kind != dbclient.MySQL && kind != dbclient.Redis {
			continue
		}
		if global {
			value.ProfileID = ""
			value.Scope = databaseLibraryScopeGlobal
		}
		if value.ID == "" || !validCatalogID(value.ID) {
			value.ID = freshDatabaseLibraryID("database_favorite_", state.databaseLibraryIDTaken)
		}
		if seenFavorites[value.ID] || slices.ContainsFunc(state.database.folders, func(folder databaseQueryFolder) bool { return folder.ID == value.ID }) {
			continue
		}
		if value.FolderID != "" {
			folder, ok := state.databaseFolderByID(value.FolderID)
			if !ok || folder.Kind != string(kind) || databaseFolderGlobal(folder) != global {
				value.FolderID = ""
			}
		}
		value.Kind, value.Name = string(kind), name
		seenFavorites[value.ID] = true
		state.database.favorites = append(state.database.favorites, value)
		if len(state.database.favorites) == databaseFavoriteLimit {
			break
		}
	}
	state.trimDatabaseLibrary()
	for _, window := range state.database.windows {
		window.syncDatabaseLibraryChoices()
	}
}

func savedDatabaseColumnViewKey(entry savedDatabaseColumnView) databaseColumnViewKey {
	return databaseColumnViewKey{profileID: entry.ProfileID, database: entry.Database, table: entry.Table}
}

func databaseColumnViewToSaved(entry databaseColumnViewKey, view databaseColumnView, updatedAt int64) savedDatabaseColumnView {
	saved := savedDatabaseColumnView{
		ProfileID: entry.profileID, Database: entry.database, Table: entry.table,
		NumberFormat: view.numberFormat, DateFormat: view.dateFormat, UpdatedAt: updatedAt,
		Columns: make([]savedDatabaseColumn, len(view.columns)),
	}
	for index, column := range view.columns {
		saved.Columns[index] = savedDatabaseColumn{Name: column.name, Width: column.width, Hidden: column.hidden, Frozen: column.frozen}
	}
	return saved
}

func databaseColumnViewFromSaved(saved savedDatabaseColumnView) databaseColumnView {
	view := databaseColumnView{
		columns:      make([]databaseViewColumn, len(saved.Columns)),
		numberFormat: saved.NumberFormat, dateFormat: saved.DateFormat,
	}
	for index, column := range saved.Columns {
		view.columns[index] = databaseViewColumn{name: column.Name, width: column.Width, hidden: column.Hidden, frozen: column.Frozen}
	}
	return view
}

func (state *State) restoreDatabaseColumnViews(saved []savedDatabaseColumnView) {
	state.database.columnViews = nil
	seen := make(map[databaseColumnViewKey]bool)
	for _, entry := range saved {
		key := savedDatabaseColumnViewKey(entry)
		profile, ok := state.databaseProfileByID(entry.ProfileID)
		if !ok || profile.Kind != dbclient.MySQL || seen[key] || entry.Database == "" || entry.Table == "" ||
			entry.UpdatedAt <= 0 || len([]byte(entry.Database)) > databaseMaxColumnNameBytes ||
			len([]byte(entry.Table)) > databaseMaxColumnNameBytes || !utf8.ValidString(entry.Database) ||
			!utf8.ValidString(entry.Table) || databaseValidateColumnView(databaseColumnViewFromSaved(entry)) != nil {
			continue
		}
		view := databaseColumnViewFromSaved(entry)
		view.numberFormat, _ = databaseValidateNumberFormat(view.numberFormat)
		view.dateFormat, _ = databaseValidateDateFormat(view.dateFormat)
		entry = databaseColumnViewToSaved(key, view, entry.UpdatedAt)
		state.database.columnViews = append(state.database.columnViews, entry)
		seen[key] = true
	}
	for _, profile := range state.database.profiles {
		state.trimDatabaseColumnViews(profile.ID)
	}
}

func cloneSavedDatabaseColumnViews(views []savedDatabaseColumnView) []savedDatabaseColumnView {
	cloned := slices.Clone(views)
	for index := range cloned {
		cloned[index].Columns = slices.Clone(cloned[index].Columns)
	}
	return cloned
}
