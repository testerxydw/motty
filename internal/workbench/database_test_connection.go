package workbench

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"motty/internal/dbclient"
	"motty/internal/i18n"
	"motty/internal/sshconn"
)

const databaseTestTimeout = 5 * time.Second

type databaseTestStatus uint8

const (
	databaseTestNone databaseTestStatus = iota
	databaseTestRunning
	databaseTestSucceeded
	databaseTestFailed
	databaseTestCanceled
	databaseTestStale
)

type databaseTestResult struct {
	Status   databaseTestStatus
	Message  string
	Elapsed  time.Duration
	Serial   uint64
	Revision uint64
}

type databaseTestSession struct {
	TestSerial uint64
	Revision   uint64
	Ctx        context.Context
	Cancel     context.CancelFunc
	Result     databaseTestResult
	connection Connection
}

func (session *databaseTestSession) cancel() {
	if session == nil {
		return
	}
	if session.Cancel != nil {
		session.Cancel()
	}
	if session.connection != nil {
		session.connection.Cancel()
	}
}

func (form *databaseProfileForm) fingerprint() string {
	return strings.Join([]string{
		string(form.kind), form.name.String(), form.address.String(), form.port.String(),
		form.database.String(), form.username.String(), form.password.String(),
		form.serverName.String(), form.hostChoice, form.credentialChoice,
		fmt.Sprintf("%t", form.tls), fmt.Sprintf("%t", form.readOnly),
		fmt.Sprintf("%t", form.productionProtection), fmt.Sprintf("%t", form.removePassword),
	}, "\x00")
}

// requestDatabaseFormRepaint asks for the frame a test state change needs. A
// click that runs through c.After repaints by itself; the key and shortcut
// paths do not, and a form that never repaints reads as a dead button.
func (state *State) requestDatabaseFormRepaint() {
	if invalidate := state.options.Invalidate; invalidate != nil {
		invalidate()
	}
}

func (state *State) cancelDatabaseTest() {
	form := &state.database.form
	if form.testSession == nil {
		return
	}
	form.testSession.cancel()
	form.testSession = nil
	form.testing = false
	form.testResult = databaseTestResult{
		Status:   databaseTestCanceled,
		Message:  state.messages.Database.TestCanceled,
		Serial:   form.testSerial,
		Revision: form.Revision,
	}
	state.requestDatabaseFormRepaint()
}

func (state *State) startDatabaseTest() {
	form := &state.database.form
	if form.testing {
		return
	}
	draft, problem := state.databaseDraftFromForm(false)
	if problem != "" {
		form.dialogError = problem
		state.requestDatabaseFormRepaint()
		return
	}
	form.dialogError = ""
	form.testSerial++
	form.Revision++
	form.testing = true
	form.testFingerprint = form.fingerprint()
	form.testResult = databaseTestResult{
		Status:   databaseTestRunning,
		Serial:   form.testSerial,
		Revision: form.Revision,
	}
	config, connection, problem := state.databaseTestConfig(draft)
	if problem != "" {
		form.testing = false
		form.testResult = databaseTestResult{
			Status:   databaseTestFailed,
			Message:  problem,
			Serial:   form.testSerial,
			Revision: form.Revision,
		}
		state.requestDatabaseFormRepaint()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), databaseTestTimeout)
	session := &databaseTestSession{
		TestSerial: form.testSerial,
		Revision:   form.Revision,
		Ctx:        ctx,
		Cancel:     cancel,
		connection: connection,
	}
	form.testSession = session
	// The attempt reports itself before it can block, so a cancel or a restart
	// is ordered behind the dial it interrupts: the attempt the user just
	// abandoned has its dial in flight, and the next one can never be the call
	// that the abandoned attempt made.
	started := make(chan struct{})
	go state.runDatabaseTest(session, config, started)
	<-started
	state.requestDatabaseFormRepaint()
}

func (state *State) databaseTestConfig(draft databaseProfileDraft) (dbclient.Config, Connection, string) {
	m := state.messages.Database
	password := draft.Password
	if password == "" && (draft.Editing || draft.Profile.CredentialID != "") {
		value, err := state.databasePassword(draft.Profile)
		if err != nil {
			return dbclient.Config{}, nil, m.TestErrorAuth
		}
		password = value
	}
	username := draft.Profile.Username
	if username == "" && draft.Profile.CredentialID != "" {
		for _, credential := range state.credentials {
			if credential.ID == draft.Profile.CredentialID {
				username = credential.User
				break
			}
		}
	}
	var connection Connection
	if draft.Profile.JumpHostID != "" {
		host, ok := state.hostByCatalogID(draft.Profile.JumpHostID)
		if !ok || !host.isSSH() || host.mosh() || state.options.Dial == nil {
			return dbclient.Config{}, nil, m.TestErrorSSH
		}
		session := Session{
			ID: state.nextSessionID, HostID: host.ID, Title: host.Label,
			Address: state.sessionAddress(host), host: host, phase: sshconn.PhaseConnecting,
		}
		state.nextSessionID++
		session.attempt, session.questions, session.role = 0, nil, sshconn.EndpointTarget
		session.endpoint = sshconn.Endpoint{Host: host.Address, Port: host.Port, User: state.login(host)}
		session.freezeDialedSSHPolicy(host)
		sshConfig, valid := state.sshConfigFor(&session, host)
		sshConfig.PrimaryShell = false
		sshConfig.NoProbes = true
		if !valid {
			return dbclient.Config{}, nil, m.TestErrorSSH
		}
		connection = state.options.Dial(sshConfig)
	}
	config := dbclient.Config{
		Kind:       draft.Capability.Kind,
		Address:    databaseAddressFor(draft.Host, draft.Port),
		Database:   draft.Profile.Database,
		Username:   username,
		Password:   password,
		TLS:        draft.Profile.TLS,
		ServerName: draft.Profile.ServerName,
		Timeout:    databaseTestTimeout,
	}
	if connection != nil {
		config.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
			return connection.DialContext(ctx, network, address)
		}
	}
	return config, connection, ""
}

// runDatabaseTest dials one attempt and delivers its result through Post. The
// started channel is closed before the dial, so the caller returns knowing the
// attempt is in flight rather than merely created.
func (state *State) runDatabaseTest(session *databaseTestSession, config dbclient.Config, started chan struct{}) {
	close(started)
	start := time.Now()
	client, err := connectDatabaseClient(session.Ctx, config)
	if err == nil && session.Ctx.Err() == nil && config.Kind == dbclient.MySQL && client != nil {
		if _, probeErr := client.Query(session.Ctx, "SELECT VERSION()", 1); probeErr != nil && session.Ctx.Err() == nil {
			err = probeErr
		}
	}
	result := databaseTestResult{
		Serial:   session.TestSerial,
		Revision: session.Revision,
		Elapsed:  time.Since(start),
	}
	m := state.messages.Database
	switch {
	case errors.Is(session.Ctx.Err(), context.Canceled), errors.Is(err, context.Canceled):
		result.Status, result.Message = databaseTestCanceled, m.TestCanceled
	case errors.Is(session.Ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		result.Status, result.Message = databaseTestFailed, m.TestTimeout
	case err != nil:
		result.Status, result.Message = databaseTestFailed, databaseTestErrorText(err, m)
	default:
		result.Status = databaseTestSucceeded
		result.Message = fmt.Sprintf(m.TestSuccessFmt, strings.ToUpper(string(config.Kind)), result.Elapsed.Milliseconds())
	}
	// The probe is released before its outcome is delivered: a result on screen
	// must not stand in front of a socket or a tunnel that is still open, and
	// whoever reads the result never races the teardown.
	if client != nil {
		_ = client.Close()
	}
	if session.connection != nil {
		session.connection.Cancel()
	}
	session.Result = result
	state.postDatabaseTestResult(result)
}

func (state *State) postDatabaseTestResult(result databaseTestResult) {
	post := state.options.Post
	if post == nil {
		return
	}
	m := state.messages.Database
	post(func() {
		form := &state.database.form
		if state.callbacksClosed.Load() || !form.open || form.testSession == nil ||
			result.Serial != form.testSerial || result.Revision != form.Revision {
			return
		}
		form.testing = false
		form.testSession = nil
		if form.testFingerprint != form.fingerprint() {
			form.testResult = databaseTestResult{
				Status:   databaseTestStale,
				Message:  m.TestStale,
				Serial:   result.Serial,
				Revision: result.Revision,
			}
		} else {
			form.testResult = result
		}
		if invalidate := state.options.Invalidate; invalidate != nil {
			invalidate()
		}
	})
}

func databaseTestErrorText(err error, m i18n.DatabaseMessages) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return m.TestCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return m.TestTimeout
	}
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "tls:"), strings.Contains(text, "x509"), strings.Contains(text, "certificate"):
		return m.TestErrorTLS
	case strings.Contains(text, "ssh"), strings.Contains(text, "host key"):
		return m.TestErrorSSH
	case strings.Contains(text, "access denied"), strings.Contains(text, "authentication"), strings.Contains(text, "invalid username"), strings.Contains(text, "wrong password"):
		return m.TestErrorAuth
	case strings.Contains(text, "permission denied"), strings.Contains(text, "permission"):
		return m.TestErrorPermission
	case strings.Contains(text, "unknown database"), strings.Contains(text, "database does not exist"), strings.Contains(text, "db index"), strings.Contains(text, "out of range"):
		return m.TestErrorDatabase
	case strings.Contains(text, "protocol"), strings.Contains(text, "unsupported database kind"), strings.Contains(text, "packet"):
		return m.TestErrorProtocol
	case strings.Contains(text, "no such host"), strings.Contains(text, "lookup "), strings.Contains(text, "connection refused"), strings.Contains(text, "dial tcp"), strings.Contains(text, "network is unreachable"), strings.Contains(text, "i/o timeout"):
		return m.TestErrorNetwork
	default:
		return m.TestErrorUnknown
	}
}

func databaseTestResultColor(state *State, status databaseTestStatus) gfx.Color {
	switch status {
	case databaseTestSucceeded:
		return state.pal.success
	case databaseTestFailed:
		return state.pal.danger
	case databaseTestStale:
		return state.pal.warning
	default:
		return state.pal.muted
	}
}
