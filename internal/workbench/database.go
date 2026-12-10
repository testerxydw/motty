package workbench

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/dbclient"
)

const (
	maxDatabaseProfiles    = 256
	maxDatabaseNameLength  = 80
	maxDatabaseLabels      = 8
	maxDatabaseLabelLength = 32
)

type databaseProfile struct {
	ID                   string
	Name                 string
	Kind                 dbclient.Kind
	Address              string
	Host                 string
	Port                 uint16
	Database             string
	Username             string
	CredentialID         string
	HostID               string
	JumpHostID           string
	TLS                  bool
	ServerName           string
	ReadOnly             bool
	ProductionProtection bool
	Groups               []string
	Tags                 []string
	Color                string
	IconStyle            string
	Favorite             bool
	LastOpenedAt         int64
}

func (state *State) databaseProfileByID(id string) (databaseProfile, bool) {
	index := slices.IndexFunc(state.database.profiles, func(entry databaseProfile) bool { return entry.ID == id })
	if index < 0 {
		return databaseProfile{}, false
	}
	return state.database.profiles[index], true
}

type databaseLibraryUI struct {
	selected    string
	search      text.Editor
	searchField ui.Field
	searchBound bool
	kindFilter  string
}

type databaseProfileForm struct {
	open                           bool
	editing                        string
	name, address, port, database  text.Editor
	username, password, serverName text.Editor
	groups, tags                   text.Editor
	kind                           dbclient.Kind
	kindChoice, hostChoice         string
	colorChoice, iconStyleChoice   string
	credentialChoice               string
	tls                            bool
	readOnly                       bool
	productionProtection           bool
	passwordShown                  bool
	removePassword                 bool
	passwordSaved                  bool
	openAfterSave                  bool
	saving                         bool
	testing                        bool
	testSerial                     uint64
	Revision                       uint64
	testFingerprint                string
	testResult                     databaseTestResult
	testSession                    *databaseTestSession
	dialogError                    string
	dialogWarning                  string
	nameField, addressField        ui.Field
	portField, databaseField       ui.Field
	usernameField, passwordField   ui.Field
	groupsField, tagsField         ui.Field
	serverField                    ui.Field
}

func (form *databaseProfileForm) editorFor(hit gfx.ID) *text.Editor {
	switch hit {
	case hitDatabaseName:
		return &form.name
	case hitDatabaseAddress:
		return &form.address
	case hitDatabasePort:
		return &form.port
	case hitDatabaseNameField:
		return &form.database
	case hitDatabaseUsername:
		return &form.username
	case hitDatabasePassword:
		return &form.password
	case hitDatabaseGroups:
		return &form.groups
	case hitDatabaseTags:
		return &form.tags
	case hitDatabaseServerName:
		return &form.serverName
	}
	return nil
}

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
	state.cancelDatabaseTest()
	testSerial, revision := form.testSerial, form.Revision
	*form = databaseProfileForm{open: true, editing: id, kind: dbclient.MySQL, colorChoice: "auto", iconStyleChoice: "auto"}
	form.testSerial, form.Revision = testSerial, revision
	capability := databaseCapabilityFor(form.kind)
	form.address = *text.NewEditor("127.0.0.1")
	form.port = *text.NewEditor(strconv.FormatUint(uint64(capability.DefaultPort), 10))
	if profile, ok := state.databaseProfileByID(id); ok {
		form.kind = profile.Kind
		form.port = *text.NewEditor(strconv.FormatUint(uint64(profile.Port), 10))
		if profile.Port == 0 {
			if _, port, parsed := databaseSplitAddress(profile.Address); parsed {
				form.port = *text.NewEditor(strconv.FormatUint(uint64(port), 10))
			}
		}
		if profile.Host != "" {
			form.address = *text.NewEditor(profile.Host)
		} else if host, _, parsed := databaseSplitAddress(profile.Address); parsed {
			form.address = *text.NewEditor(host)
		}
		form.tls, form.readOnly, form.productionProtection = profile.TLS, profile.ReadOnly, profile.ProductionProtection
		if slices.Contains(databaseBadgeIconStyles, profile.IconStyle) {
			form.iconStyleChoice = profile.IconStyle
		}
		if slices.Contains(databaseBadgeColors, profile.Color) {
			form.colorChoice = profile.Color
		}
		form.name.Insert(profile.Name)
		form.database.Insert(profile.Database)
		form.username.Insert(profile.Username)
		form.serverName.Insert(profile.ServerName)
		form.groups.Insert(strings.Join(profile.Groups, ", "))
		form.tags.Insert(strings.Join(profile.Tags, ", "))
		form.hostChoice = profile.HostID
		form.credentialChoice = state.databaseCredentialChoice(profile.CredentialID)
		form.passwordSaved = state.databaseHasSavedPassword(profile)
		if tabs := state.databaseOpenTabCountForProfile(id); tabs > 0 {
			form.dialogWarning = fmt.Sprintf(m.EditClosesTabsFmt, tabs)
		}
	}
	form.kindChoice = state.databaseKindChoice(form.kind)
	form.nameField.Bind(&form.name)
	form.addressField.Bind(&form.address)
	form.portField.Bind(&form.port)
	form.databaseField.Bind(&form.database)
	form.usernameField.Bind(&form.username)
	form.passwordField.Bind(&form.password)
	form.groupsField.Bind(&form.groups)
	form.tagsField.Bind(&form.tags)
	form.serverField.Bind(&form.serverName)
	state.modal = modalDatabaseProfile
}

func (state *State) databaseKindChoices() []string {
	kinds := databaseAvailableKinds()
	choices := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		choices = append(choices, string(kind))
	}
	return choices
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

// databaseDraftFromForm reads the dialog into a draft. requireName separates
// saving, where a bookmark needs a name, from testing a connection, where the
// name is a save-time field and an empty one must not refuse the test.
func (state *State) databaseDraftFromForm(requireName bool) (databaseProfileDraft, string) {
	form, m := &state.database.form, state.messages.Database
	draft := databaseDefaultDraft(form.kind)
	draft.ProfileID = form.editing
	draft.Editing = form.editing != ""
	if previous, ok := state.databaseProfileByID(form.editing); ok {
		draft.Profile.Favorite = previous.Favorite
		draft.Profile.LastOpenedAt = previous.LastOpenedAt
	}
	// "auto" keeps the stored fields empty so old bookmarks need no migration.
	if form.iconStyleChoice != "auto" && slices.Contains(databaseBadgeIconStyles, form.iconStyleChoice) {
		draft.Profile.IconStyle = form.iconStyleChoice
	}
	if form.colorChoice != "auto" && slices.Contains(databaseBadgeColors, form.colorChoice) {
		draft.Profile.Color = form.colorChoice
	}
	draft.Profile.Groups = databaseLabels(form.groups.String())
	draft.Profile.Tags = databaseLabels(form.tags.String())
	draft.Profile.Name = cleanSnippetText(form.name.String(), maxDatabaseNameLength)
	draft.Profile.Database = strings.TrimSpace(form.database.String())
	draft.Profile.Username = strings.TrimSpace(form.username.String())
	draft.Profile.CredentialID = state.databaseCredentialID(form.credentialChoice)
	draft.Profile.HostID = state.databaseHostID(form.hostChoice)
	if form.hostChoice != "" && draft.Profile.HostID == "" {
		// The form points at an SSH host that has since been removed or has
		// stopped being usable. Dropping the reference here would quietly
		// rewrite the bookmark into a direct connection, so the draft is
		// refused while the form still shows the host the user picked.
		return draft, m.ErrorHostUnavailable
	}
	draft.Profile.JumpHostID = draft.Profile.HostID
	draft.Profile.TLS = form.tls
	draft.Profile.ServerName = strings.TrimSpace(form.serverName.String())
	draft.Profile.ReadOnly = form.readOnly
	draft.Profile.ProductionProtection = form.productionProtection
	draft.Host = strings.TrimSpace(form.address.String())
	if portText := strings.TrimSpace(form.port.String()); portText != "" {
		number, err := strconv.ParseUint(portText, 10, 16)
		if err != nil || number == 0 {
			return draft, m.ErrorPort
		}
		draft.Port = uint16(number)
	}
	draft.Password = form.password.String()
	draft.PasswordTouched = draft.Password != ""
	draft.RemovePassword = form.removePassword
	draft.OpenAfterSave = form.openAfterSave
	if requireName && draft.Profile.Name == "" {
		return draft, m.ErrorName
	}
	if problem := normalizeDatabaseDraft(&draft, m); problem != "" {
		return draft, problem
	}
	return draft, ""
}

// databaseLabels reads a comma-separated field into the bounded list a profile
// stores. Group and tag fields are free text, so blanks and duplicates are
// dropped here instead of leaking into the catalog and the saved file.
func databaseLabels(value string) []string {
	parts := strings.Split(value, ",")
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		label := cleanSnippetText(strings.TrimSpace(part), maxDatabaseLabelLength)
		if label == "" || slices.Contains(labels, label) {
			continue
		}
		labels = append(labels, label)
		if len(labels) == maxDatabaseLabels {
			break
		}
	}
	if len(labels) == 0 {
		return nil
	}
	return labels
}

func (state *State) submitDatabaseProfile() {
	form := &state.database.form
	if form.saving || form.testing {
		return
	}
	draft, problem := state.databaseDraftFromForm(true)
	if problem != "" {
		form.dialogError = problem
		state.requestDatabaseFormRepaint()
		return
	}
	if draft.Profile.ID == "" {
		draft.Profile.ID = freshDatabaseProfileID(func(candidate string) bool {
			_, taken := state.databaseProfileByID(candidate)
			return taken
		})
	}
	form.saving = true
	coordinator := state.newDatabaseSaveCoordinator(draft)
	problem = coordinator.run()
	form.saving = false
	if problem != "" {
		form.dialogError = problem
		return
	}
	form.password, form.removePassword = text.Editor{}, false
	// The saved profile is new or edited: rebuild the hosts page's list so its
	// database group shows it at once, rather than after the next reload.
	state.rebuildHostTreeRows()
	state.closeModal()
}

// databaseEditorFor names the editor a database dialog's field hit owns.
func (state *State) databaseEditorFor(hit gfx.ID) *text.Editor {
	return state.database.form.editorFor(hit)
}

// databaseCredentialDeleteBlocked keeps a credential a saved profile still
// names from being deleted, and says why in the status line.
func (state *State) databaseCredentialDeleteBlocked(id string) bool {
	if !slices.ContainsFunc(state.database.profiles, func(profile databaseProfile) bool {
		return profile.CredentialID == id
	}) {
		return false
	}
	state.status = state.messages.Database.ErrorCredentialInUse
	return true
}

// databaseHostDeleteBlocked says a saved database profile still names the host.
func (state *State) databaseHostDeleteBlocked(host Host) string {
	for _, profile := range state.database.profiles {
		if profile.HostID == host.CatalogID {
			return fmt.Sprintf(state.messages.Database.HostDeleteBlockedDatabaseFmt, host.Label)
		}
	}
	return ""
}

func (state *State) askDeleteDatabaseProfile(id string) {
	if _, ok := state.databaseProfileByID(id); !ok {
		return
	}
	state.database.pendingDelete = id
	state.database.deleteAck = false
	state.modal = modalDeleteDatabase
}

// resetDatabaseModal clears what a database dialog owned when the shared modal
// closes, so a late result cannot land in the next dialog.
func (state *State) resetDatabaseModal() {
	if state.modal == modalDatabaseProfile {
		state.database.form = databaseProfileForm{}
	}
	if state.modal == modalDeleteDatabase {
		state.database.pendingDelete = ""
		state.database.deleteAck = false
	}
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
	// The hosts page's database group loses the row now, not on the next reload.
	state.rebuildHostTreeRows()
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
		case hitDatabaseTestConnection:
			if state.database.form.testing {
				state.cancelDatabaseTest()
			} else {
				state.startDatabaseTest()
			}
		case hitDatabaseRemovePassword:
			state.database.form.removePassword = true
			state.database.form.passwordSaved = false
			state.database.form.dialogError = ""
			state.requestDatabaseFormRepaint()
		case hitDatabaseCancel, hitDatabaseClose:
			state.cancelDatabaseTest()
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
	if state.modal == modalDatabaseSecurity {
		switch id {
		case hitDatabaseSecurityAccept:
			pending := state.database.pendingCatalogToggle
			state.applyCatalogSecurity(pending.profileID, pending.kind, false)
			state.database.pendingCatalogToggle = databaseCatalogToggle{}
			state.closeModal()
		case hitDatabaseCancel, hitDatabaseClose:
			state.database.pendingCatalogToggle = databaseCatalogToggle{}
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
	case id.Scope() == hitDatabaseCatalogProduction, id.Scope() == hitDatabaseCatalogReadOnly:
		state.toggleCatalogSecurity(id)
	default:
		return false
	}
	return true
}

// toggleCatalogSecurity applies a catalog-row switch flip. The safe direction
// (turning a gate on) applies and saves at once; the dangerous direction
// (turning a gate off) opens the pending confirmation so the intent survives
// the dialog round trip.
func (state *State) toggleCatalogSecurity(id gfx.ID) {
	index, ok := id.In(id.Scope())
	if !ok || index < 0 || index >= len(state.database.profiles) {
		return
	}
	production := id.Scope() == hitDatabaseCatalogProduction
	profile := &state.database.profiles[index]
	if production {
		if profile.ProductionProtection {
			state.database.pendingCatalogToggle = databaseCatalogToggle{profileID: profile.ID, kind: "production", on: false}
			state.openSecurityConfirmDialog("production")
			return
		}
		state.applyCatalogSecurity(profile.ID, "production", true)
		return
	}
	if profile.ReadOnly {
		state.database.pendingCatalogToggle = databaseCatalogToggle{profileID: profile.ID, kind: "readonly", on: false}
		state.openSecurityConfirmDialog("readonly")
		return
	}
	state.applyCatalogSecurity(profile.ID, "readonly", true)
}

// databaseCatalogToggle holds the catalog-row gate-off intent while the
// confirmation dialog is up: which profile and which gate to turn off.
type databaseCatalogToggle struct {
	profileID string
	kind      string
	on        bool
}

// openSecurityConfirmDialog raises the catalog toggle confirmation. kind is
// "production" or "readonly": the gate the pending intent would turn off.
func (state *State) openSecurityConfirmDialog(kind string) {
	state.database.pendingCatalogToggle.kind = kind
	state.database.catalogSecurityAck = false
	state.modal = modalDatabaseSecurity
	state.invalidateWindow()
}
func (state *State) applyCatalogSecurity(profileID, kind string, on bool) {
	for index := range state.database.profiles {
		if state.database.profiles[index].ID != profileID {
			continue
		}
		if kind == "production" {
			state.database.profiles[index].ProductionProtection = on
		} else {
			state.database.profiles[index].ReadOnly = on
		}
		break
	}
	for _, window := range state.database.windows {
		if window.profile.ID != profileID {
			continue
		}
		if kind == "production" {
			window.profile.ProductionProtection = on
			if !on {
				window.lockProductionWrites()
			}
		} else {
			window.applyReadOnly(on)
		}
		window.invalidate()
	}
	state.save()
	// The read-only and production badges in the hosts page's row follow at once.
	state.rebuildHostTreeRows()
	state.invalidateWindow()
}

// databaseHasSavedPassword reports whether the vault actually holds this
// bookmark's own password. Only the names are read: the form asks whether a
// secret exists, never what it is, so the keep-placeholder and the removal
// button follow the store instead of the editing mode.
func (state *State) databaseHasSavedPassword(profile databaseProfile) bool {
	if profile.ID == "" || profile.CredentialID != "" || state.secrets.vault == nil {
		return false
	}
	names, err := state.secrets.vault.Names()
	if err != nil {
		return false
	}
	return slices.Contains(names, databaseSecretName(profile.ID))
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
