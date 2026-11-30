package workbench

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	maxDatabaseProfiles   = 256
	maxDatabaseNameLength = 80
)

type databaseProfile struct {
	ID                   string
	Name                 string
	Kind                 dbclient.Kind
	Address              string
	Database             string
	Username             string
	CredentialID         string
	HostID               string
	TLS                  bool
	ServerName           string
	ReadOnly             bool
	ProductionProtection bool
}

type savedDatabaseProfile struct {
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	Kind                 string `json:"kind"`
	Address              string `json:"address"`
	Database             string `json:"database,omitempty"`
	Username             string `json:"username,omitempty"`
	CredentialID         string `json:"credential_id,omitempty"`
	HostID               string `json:"host_id,omitempty"`
	TLS                  bool   `json:"tls,omitempty"`
	ServerName           string `json:"server_name,omitempty"`
	ReadOnly             bool   `json:"read_only,omitempty"`
	ProductionProtection bool   `json:"production_protection,omitempty"`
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

func (state *State) databaseProfileByID(id string) (databaseProfile, bool) {
	index := slices.IndexFunc(state.database.profiles, func(entry databaseProfile) bool { return entry.ID == id })
	if index < 0 {
		return databaseProfile{}, false
	}
	return state.database.profiles[index], true
}

func (state *State) savedDatabaseProfiles() []savedDatabaseProfile {
	var saved []savedDatabaseProfile
	for _, entry := range state.database.profiles {
		saved = append(saved, savedDatabaseProfile{
			ID: entry.ID, Name: entry.Name, Kind: string(entry.Kind), Address: entry.Address,
			Database: entry.Database, Username: entry.Username, CredentialID: entry.CredentialID,
			HostID: entry.HostID, TLS: entry.TLS, ServerName: entry.ServerName,
			ReadOnly: entry.ReadOnly, ProductionProtection: entry.ProductionProtection,
		})
	}
	return saved
}

func decodeDatabaseProfiles(saved []savedDatabaseProfile) []databaseProfile {
	var profiles []databaseProfile
	for _, entry := range saved {
		kind := dbclient.Kind(strings.ToLower(strings.TrimSpace(entry.Kind)))
		name := cleanSnippetText(entry.Name, maxDatabaseNameLength)
		address := strings.TrimSpace(entry.Address)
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
		profiles = append(profiles, databaseProfile{
			ID: entry.ID, Name: name, Kind: kind, Address: address, Database: strings.TrimSpace(entry.Database),
			Username: strings.TrimSpace(entry.Username), CredentialID: entry.CredentialID, HostID: entry.HostID,
			TLS: entry.TLS, ServerName: strings.TrimSpace(entry.ServerName),
			ReadOnly: entry.ReadOnly, ProductionProtection: entry.ProductionProtection,
		})
	}
	return profiles
}

func validDatabaseAddress(address string) bool {
	host, port, err := net.SplitHostPort(address)
	return err == nil && host != "" && port != "" && func() bool {
		number, err := strconv.Atoi(port)
		return err == nil && number > 0 && number <= 65535
	}()
}

func (state *State) restoreDatabaseProfiles(saved savedState) {
	profiles := decodeDatabaseProfiles(saved.DatabaseProfiles)
	for index := len(state.database.windows) - 1; index >= 0; index-- {
		window := state.database.windows[index]
		previous, hadPrevious := state.databaseProfileByID(window.profile.ID)
		currentIndex := slices.IndexFunc(profiles, func(entry databaseProfile) bool { return entry.ID == window.profile.ID })
		if !hadPrevious || currentIndex < 0 || previous != profiles[currentIndex] {
			window.close()
		}
	}
	state.database.profiles = profiles
	state.restoreDatabaseColumnViews(saved.DatabaseColumnViews)
	state.database.library.selected = ""
}

var databaseHits = tree.Feature("databases")

var (
	hitDatabaseAdd          = tree.ID(databaseHits, "add")
	hitDatabaseOpenList     = tree.Sub(databaseHits, tree.Name("open"))
	hitDatabaseEditList     = tree.Sub(databaseHits, tree.Name("edit"))
	hitDatabaseDeleteList   = tree.Sub(databaseHits, tree.Name("delete"))
	hitDatabaseSubmit       = tree.ID(databaseHits, "submit")
	hitDatabaseCancel       = tree.ID(databaseHits, "cancel")
	hitDatabaseClose        = tree.ID(databaseHits, "close")
	hitDatabaseName         = tree.ID(databaseHits, "name")
	hitDatabaseAddress      = tree.ID(databaseHits, "address")
	hitDatabaseNameField    = tree.ID(databaseHits, "database")
	hitDatabaseUsername     = tree.ID(databaseHits, "username")
	hitDatabasePassword     = tree.ID(databaseHits, "password")
	hitDatabaseServerName   = tree.ID(databaseHits, "server-name")
	hitDatabaseReadOnly     = tree.ID(databaseHits, "read-only")
	hitDatabaseProduction   = tree.ID(databaseHits, "production-protection")
	hitDatabaseDeleteAccept = tree.ID(databaseHits, "delete-accept")
)

type databaseLibraryUI struct {
	selected string
	search   text.Editor
}

type databaseProfileForm struct {
	open                           bool
	editing                        string
	name, address, database        text.Editor
	username, password, serverName text.Editor
	kind                           dbclient.Kind
	kindChoice, hostChoice         string
	credentialChoice               string
	tls                            bool
	readOnly                       bool
	productionProtection           bool
	passwordShown                  bool
	dialogError                    string
	nameField, addressField        ui.Field
	databaseField, usernameField   ui.Field
	passwordField, serverField     ui.Field
}

// editorFor names the field the profile dialog has focused, so the window's
// EditorFor only forwards the hit.
func (form *databaseProfileForm) editorFor(hit gfx.ID) *text.Editor {
	switch hit {
	case hitDatabaseName:
		return &form.name
	case hitDatabaseAddress:
		return &form.address
	case hitDatabaseNameField:
		return &form.database
	case hitDatabaseUsername:
		return &form.username
	case hitDatabasePassword:
		return &form.password
	case hitDatabaseServerName:
		return &form.serverName
	}
	return nil
}

// databaseProfileSubmitsOn reports that Enter in one of the profile dialog's
// fields, with no composition in progress, is the dialog's submit.
func (state *State) databaseProfileSubmitsOn(event gfx.KeyEvent) bool {
	if state.modal != modalDatabaseProfile || event.Key != gfx.KeyEnter || event.Repeat {
		return false
	}
	editor := state.database.form.editorFor(event.Target)
	if editor == nil {
		return false
	}
	_, composing := editor.Composition()
	return !composing
}

func (state *State) openDatabaseProfileDialog(id string) {
	form, m := &state.database.form, state.messages.Database
	*form = databaseProfileForm{open: true, editing: id, kind: dbclient.MySQL}
	if profile, ok := state.databaseProfileByID(id); ok {
		form.kind, form.tls = profile.Kind, profile.TLS
		form.readOnly, form.productionProtection = profile.ReadOnly, profile.ProductionProtection
		form.name.Insert(profile.Name)
		form.address.Insert(profile.Address)
		form.database.Insert(profile.Database)
		form.username.Insert(profile.Username)
		form.serverName.Insert(profile.ServerName)
		form.hostChoice = profile.HostID
		form.credentialChoice = state.databaseCredentialChoice(profile.CredentialID)
		if profile.CredentialID == "" && state.secrets.vault != nil {
			if value, found, err := state.secrets.vault.Get(databaseSecretName(id)); err != nil {
				form.dialogError = fmt.Sprintf(m.ErrorVaultFmt, state.vaultErrorText(err))
			} else if found {
				form.password.Insert(value)
			}
		}
	} else {
		if form.kind == dbclient.MySQL {
			form.address.Insert("127.0.0.1:3306")
		} else {
			form.address.Insert("127.0.0.1:6379")
		}
	}
	form.nameField.Bind(&form.name)
	form.addressField.Bind(&form.address)
	form.databaseField.Bind(&form.database)
	form.usernameField.Bind(&form.username)
	form.passwordField.Bind(&form.password)
	form.serverField.Bind(&form.serverName)
	form.kindChoice = state.databaseKindChoice(form.kind)
	state.modal = modalDatabaseProfile
}

func (state *State) databaseKindChoices() []string {
	return []string{string(dbclient.MySQL), string(dbclient.Redis)}
}

func (state *State) databaseKindChoice(kind dbclient.Kind) string {
	return string(kind)
}

func (state *State) databaseHostChoices() []string {
	choices := []string{""}
	for _, host := range state.hosts {
		if host.isSSH() && !host.mosh() {
			choices = append(choices, host.CatalogID)
		}
	}
	if choice := state.database.form.hostChoice; choice != "" && !slices.Contains(choices, choice) {
		choices = append(choices, choice)
	}
	return choices
}

func (state *State) databaseHostLabel(choice string) string {
	if choice == "" {
		return state.messages.Database.Direct
	}
	if host, ok := state.hostByCatalogID(choice); ok {
		return host.Label + " · " + host.Address
	}
	return choice
}

func (state *State) databaseHostChoice(id string) string {
	if id == "" {
		return ""
	}
	if host, ok := state.hostByCatalogID(id); ok && host.isSSH() && !host.mosh() {
		return id
	}
	return ""
}

func (state *State) databaseHostID(choice string) string {
	return state.databaseHostChoice(choice)
}

func (state *State) databaseCredentialChoices() []string {
	choices := []string{""}
	for _, entry := range state.credentials {
		choices = append(choices, entry.ID)
	}
	return choices
}

func (state *State) databaseCredentialLabel(choice string) string {
	if choice == "" {
		return state.messages.Database.ProfilePassword
	}
	for _, entry := range state.credentials {
		if entry.ID == choice {
			if entry.User != "" {
				return entry.Name + " · " + entry.User
			}
			return entry.Name
		}
	}
	return choice
}

func (state *State) databaseCredentialChoice(id string) string {
	if id == "" {
		return ""
	}
	if slices.ContainsFunc(state.credentials, func(entry credential) bool { return entry.ID == id }) {
		return id
	}
	return ""
}

func (state *State) databaseCredentialID(choice string) string {
	return state.databaseCredentialChoice(choice)
}

func (state *State) databaseProfileFromForm() (databaseProfile, bool) {
	form, m := &state.database.form, state.messages.Database
	address := strings.TrimSpace(form.address.String())
	database := strings.TrimSpace(form.database.String())
	username := strings.TrimSpace(form.username.String())
	serverName := strings.TrimSpace(form.serverName.String())
	kind := dbclient.Kind(form.kindChoice)
	switch {
	case !validDatabaseAddress(address):
		form.dialogError = m.ErrorAddress
		return databaseProfile{}, false
	case len(username) > 255 || len(form.password.String()) > 4096:
		form.dialogError = m.ErrorLogin
		return databaseProfile{}, false
	case len(database) > 255 || len(serverName) > 253:
		form.dialogError = m.ErrorDatabase
		return databaseProfile{}, false
	case form.hostChoice != "" && state.databaseHostChoice(form.hostChoice) != form.hostChoice:
		form.dialogError = m.ErrorHostUnavailable
		return databaseProfile{}, false
	case kind == dbclient.Redis && database != "":
		number, err := strconv.Atoi(database)
		if err != nil || number < 0 {
			form.dialogError = m.ErrorRedisDatabase
			return databaseProfile{}, false
		}
	}
	return databaseProfile{
		ID: form.editing, Kind: kind, Address: address, Database: database, Username: username,
		CredentialID: state.databaseCredentialID(form.credentialChoice), HostID: state.databaseHostID(form.hostChoice),
		TLS: form.tls, ServerName: serverName,
		ReadOnly: form.readOnly, ProductionProtection: form.productionProtection,
	}, true
}

func (state *State) submitDatabaseProfile() {
	form, m := &state.database.form, state.messages.Database
	name := cleanSnippetText(form.name.String(), maxDatabaseNameLength)
	switch {
	case name == "":
		form.dialogError = m.ErrorName
		return
	case slices.ContainsFunc(state.database.profiles, func(entry databaseProfile) bool {
		return entry.ID != form.editing && strings.EqualFold(entry.Name, name)
	}):
		form.dialogError = m.ErrorNameTaken
		return
	case form.editing == "" && len(state.database.profiles) >= maxDatabaseProfiles:
		form.dialogError = m.ErrorTooMany
		return
	}
	profile, ok := state.databaseProfileFromForm()
	if !ok {
		return
	}
	profile.Name = name
	if profile.ID == "" {
		profile.ID = freshDatabaseProfileID(func(candidate string) bool {
			_, taken := state.databaseProfileByID(candidate)
			return taken
		})
	}
	vaultFile := state.secrets.vault
	value := form.password.String()
	if profile.CredentialID == "" && value != "" {
		if vaultFile == nil {
			form.dialogError = fmt.Sprintf(m.ErrorVaultFmt, state.messages.VaultUnavailable)
			return
		}
		if err := vaultFile.Prepare(); err != nil {
			form.dialogError = fmt.Sprintf(m.ErrorVaultFmt, state.vaultErrorText(err))
			return
		}
		if err := vaultFile.Set(databaseSecretName(profile.ID), value); err != nil {
			form.dialogError = fmt.Sprintf(m.ErrorVaultFmt, state.vaultErrorText(err))
			return
		}
	} else if profile.CredentialID != "" && vaultFile != nil {
		if err := vaultFile.Delete(databaseSecretName(profile.ID)); err != nil {
			form.dialogError = fmt.Sprintf(m.ErrorVaultFmt, state.vaultErrorText(err))
			return
		}
	}
	if index := slices.IndexFunc(state.database.profiles, func(entry databaseProfile) bool { return entry.ID == profile.ID }); index >= 0 {
		state.database.profiles[index] = profile
	} else {
		state.database.profiles = append(state.database.profiles, profile)
	}
	state.database.library.selected = profile.ID
	state.closeDatabaseWindowsForProfile(profile.ID)
	state.closeModal()
	state.save()
}

func (state *State) askDeleteDatabaseProfile(id string) {
	if _, ok := state.databaseProfileByID(id); !ok {
		return
	}
	state.database.pendingDelete = id
	state.modal = modalDeleteDatabase
}

func (state *State) deleteDatabaseProfile(id string) {
	index := slices.IndexFunc(state.database.profiles, func(entry databaseProfile) bool { return entry.ID == id })
	if index < 0 {
		return
	}
	if state.database.library.selected == id {
		state.database.library.selected = ""
	}
	if state.secrets.vault != nil {
		if err := state.secrets.vault.Delete(databaseSecretName(id)); err != nil {
			state.status = state.hostPasswordSaveError(err)
			return
		}
	}
	state.database.profiles = slices.Delete(state.database.profiles, index, index+1)
	state.database.favorites = slices.DeleteFunc(state.database.favorites, func(entry databaseFavorite) bool { return entry.ProfileID == id })
	state.database.folders = slices.DeleteFunc(state.database.folders, func(entry databaseQueryFolder) bool { return entry.ProfileID == id })
	state.database.columnViews = slices.DeleteFunc(state.database.columnViews, func(entry savedDatabaseColumnView) bool { return entry.ProfileID == id })
	state.closeDatabaseWindowsForProfile(id)
	state.database.pendingDelete = ""
	state.closeModal()
	state.save()
}

func (state *State) closeDatabaseWindowsForProfile(id string) {
	for index := len(state.database.windows) - 1; index >= 0; index-- {
		if state.database.windows[index].profile.ID == id {
			state.database.windows[index].close()
		}
	}
}

func (state *State) clickDatabaseLibrary(id gfx.ID) bool {
	if state.modal == modalDatabaseProfile {
		switch id {
		case hitDatabaseSubmit:
			state.submitDatabaseProfile()
		case hitDatabaseCancel, hitDatabaseClose:
			state.closeModal()
		}
		return true
	}
	if state.modal == modalDeleteDatabase {
		switch id {
		case hitDatabaseDeleteAccept:
			state.deleteDatabaseProfile(state.database.pendingDelete)
		case hitDatabaseCancel, hitDatabaseClose:
			state.database.pendingDelete = ""
			state.closeModal()
		}
		return true
	}
	if state.activeSection != sectionDatabases || state.modal != modalNone {
		return false
	}
	switch {
	case id == hitDatabaseAdd:
		state.openDatabaseProfileDialog("")
	case id.Scope() == hitDatabaseOpenList:
		index, ok := id.In(hitDatabaseOpenList)
		if ok && index >= 0 && index < len(state.database.profiles) {
			state.openDatabaseWindow(state.database.profiles[index])
		}
	case id.Scope() == hitDatabaseEditList:
		index, ok := id.In(hitDatabaseEditList)
		if ok && index >= 0 && index < len(state.database.profiles) {
			state.openDatabaseProfileDialog(state.database.profiles[index].ID)
		}
	case id.Scope() == hitDatabaseDeleteList:
		index, ok := id.In(hitDatabaseDeleteList)
		if ok && index >= 0 && index < len(state.database.profiles) {
			state.askDeleteDatabaseProfile(state.database.profiles[index].ID)
		}
	default:
		return false
	}
	return true
}

func (state *State) databasePassword(profile databaseProfile) (string, error) {
	m := state.messages.Database
	if state.secrets.vault == nil {
		if profile.CredentialID != "" {
			return "", fmt.Errorf("%s", state.messages.VaultUnavailable)
		}
		return "", nil
	}
	if profile.CredentialID != "" && !slices.ContainsFunc(state.credentials, func(entry credential) bool { return entry.ID == profile.CredentialID }) {
		return "", fmt.Errorf("%s", m.ErrorCredentialMissing)
	}
	name := databaseSecretName(profile.ID)
	if profile.CredentialID != "" {
		name = credentialSecretName(profile.CredentialID)
	}
	value, found, err := state.secrets.vault.Get(name)
	if err != nil {
		return "", err
	}
	if !found && profile.CredentialID != "" {
		return "", fmt.Errorf("%s", m.ErrorCredentialMissing)
	}
	return value, nil
}
