package cli

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/permgps/herdr-telegram-agents/internal/app"
	"github.com/permgps/herdr-telegram-agents/internal/compose"
	"github.com/permgps/herdr-telegram-agents/internal/domain"
	"github.com/permgps/herdr-telegram-agents/internal/testkit"
)

// scriptProbe is a Telegram that accepts or rejects the token and reports
// the given groups as chosen.
type scriptProbe struct {
	rejected bool
	groups   []domain.GroupCandidate
}

func (p scriptProbe) Identity(context.Context) (domain.BotIdentity, error) {
	if p.rejected {
		return domain.BotIdentity{}, domain.ErrBotUnauthorized
	}
	return domain.BotIdentity{ID: 42, Username: "agents_bot"}, nil
}

func (p scriptProbe) Candidates(ctx context.Context) (<-chan domain.GroupCandidate, error) {
	out := make(chan domain.GroupCandidate, len(p.groups))
	for _, g := range p.groups {
		out <- g
	}
	return out, nil // stays open: Telegram keeps polling
}

// useRealWizard runs the real wizard (app.Setup) against an in-memory store
// and the scripted Telegram, so the flag-driven answers are what is tested.
func useRealWizard(t *testing.T, store *testkit.MemConfigStore, probe scriptProbe, sup *fakeSupervisor) {
	t.Helper()
	wire.buildSetup = func(_ compose.PluginEnv, ui domain.SetupUI, log *slog.Logger, onlyChat int64) setupRunner {
		s := app.NewSetup(store, func(string) (domain.SetupProbe, error) { return probe, nil }, ui, compose.Clock(), log)
		s.SiblingWait = 20 * time.Millisecond
		s.OnlyChat = onlyChat
		return s
	}
	wire.buildSupervisor = func(compose.PluginEnv, *slog.Logger) supervisor { return sup }
	t.Setenv("HERDR_PLUGIN_CONFIG_DIR", "")
	t.Setenv("HERDR_PLUGIN_STATE_DIR", "")
	t.Setenv("TELEGRAM_BOT_TOKEN", "123:secret")
}

var (
	groupA = domain.GroupCandidate{ChatID: -1001, Title: "Laptop agents", FromID: 7, FromUsername: "alex"}
	groupB = domain.GroupCandidate{ChatID: -1002, Title: "Old group", FromID: 7, FromUsername: "alex"}
)

func TestSetupChoosesGroupByFlags(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		groups    []domain.GroupCandidate
		code      int
		saveChat  int64 // 0: nothing saved
		wantOut   []string
		wantErr   string
		wantStart bool
	}{
		{name: "one group is saved without asking", groups: []domain.GroupCandidate{groupA}, code: exitOK, saveChat: -1001,
			wantOut: []string{"https://t.me/agents_bot?start=setup", "Seen: \"Laptop agents\"", "Saved: group", "Daemon started (pid 91)"}, wantStart: true},
		{name: "several groups are listed", groups: []domain.GroupCandidate{groupA, groupB}, code: exitError,
			wantErr: "-1001", wantOut: nil},
		{name: "--chat picks one of several", args: []string{"--chat", "-1002"}, groups: []domain.GroupCandidate{groupA, groupB}, code: exitOK,
			saveChat: -1002, wantOut: []string{"Ignored: chat -1001"}, wantStart: true},
		{name: "no group before the timeout", args: []string{"--timeout", "100ms"}, code: exitError,
			wantErr: "no group was chosen within 100ms"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testEnv(t)
			store := testkit.NewMemConfigStore()
			sup := &fakeSupervisor{startPID: 91}
			useRealWizard(t, store, scriptProbe{groups: tc.groups}, sup)
			code, stdout, stderr := runCLI(t, append([]string{"setup"}, tc.args...)...)
			if code != tc.code {
				t.Fatalf("exit = %d, want %d\nstdout: %s\nstderr: %s", code, tc.code, stdout, stderr)
			}
			for _, w := range tc.wantOut {
				if !strings.Contains(stdout, w) {
					t.Errorf("stdout lacks %q:\n%s", w, stdout)
				}
			}
			if tc.wantErr != "" && !strings.Contains(stderr, tc.wantErr) {
				t.Errorf("stderr lacks %q:\n%s", tc.wantErr, stderr)
			}
			if tc.name == "several groups are listed" && !strings.Contains(stderr, "Old group") {
				t.Errorf("stderr should list every group:\n%s", stderr)
			}
			if strings.Contains(stdout+stderr, "123:secret") {
				t.Error("the token was printed")
			}
			saved, err := store.Load(context.Background())
			if tc.saveChat == 0 && err == nil {
				t.Errorf("config saved for chat %d, want none", saved.ChatID)
			}
			if tc.saveChat != 0 && (err != nil || saved.ChatID != tc.saveChat || saved.BotToken != "123:secret") {
				t.Errorf("saved = %+v, %v; want chat %d", saved, err, tc.saveChat)
			}
			if started := len(sup.calls) > 0 && sup.calls[len(sup.calls)-1] == "start"; started != tc.wantStart {
				t.Errorf("daemon started = %v, want %v (calls %v)", started, tc.wantStart, sup.calls)
			}
		})
	}
}

func TestSetupRejectedTokenAndKeptConfig(t *testing.T) {
	testEnv(t)
	store := testkit.NewMemConfigStore()
	sup := &fakeSupervisor{startPID: 92}
	useRealWizard(t, store, scriptProbe{rejected: true}, sup)
	savedStdin := stdin
	stdin = strings.NewReader("")
	t.Cleanup(func() { stdin = savedStdin })
	code, _, stderr := runCLI(t, "setup", "--token-stdin")
	if code != exitError || !strings.Contains(stderr, "no bot token") {
		t.Fatalf("empty stdin: exit = %d, stderr = %q", code, stderr)
	}
	stdin = strings.NewReader("123:secret\n")
	code, _, stderr = runCLI(t, "setup", "--token-stdin")
	if code != exitError || !strings.Contains(stderr, "not accepted") || len(sup.calls) != 0 {
		t.Fatalf("rejected: exit = %d, stderr = %q, calls = %v", code, stderr, sup.calls)
	}

	// An existing configuration is kept without --reconfigure, and the
	// daemon is started if it is not running.
	if err := store.Save(context.Background(), domain.Config{Version: domain.ConfigVersion, BotToken: "9:old", ChatID: -5, ChatTitle: "Kept"}); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runCLI(t, "setup")
	if code != exitOK || !strings.Contains(stdout, "Keeping the current configuration") || !strings.Contains(stdout, `Daemon started (pid 92) for group "Kept"`) {
		t.Fatalf("kept: exit = %d, stdout = %q", code, stdout)
	}
	if got, _ := store.Load(context.Background()); got.BotToken != "9:old" {
		t.Fatalf("config replaced: %+v", got)
	}
}

// Setup polls getUpdates for the group choice. A daemon polling the same bot
// would take the poll from it (and be taken from in turn, since the daemon
// rides out a short 409 streak), so the daemon is stopped while the wizard
// listens, and started again when nothing was saved.
func TestSetupStopsTheDaemonOnlyForTheSameBot(t *testing.T) {
	old := domain.Config{Version: domain.ConfigVersion, BotToken: "123:secret", ChatID: -5, ChatTitle: "Old"}
	cases := []struct {
		name      string
		saved     domain.Config
		args      []string
		groups    []domain.GroupCandidate
		wantCalls []string // supervisor calls other than status
	}{
		{name: "same bot, saved: stopped, then started with the new configuration", saved: old, groups: []domain.GroupCandidate{groupA},
			wantCalls: []string{"stop", "restart"}},
		{name: "same bot, nothing saved: stopped, then started again", saved: old, args: []string{"--timeout", "200ms"},
			wantCalls: []string{"stop", "start"}},
		{name: "another bot: left running", saved: domain.Config{Version: domain.ConfigVersion, BotToken: "9:other", ChatID: -5}, groups: []domain.GroupCandidate{groupA},
			wantCalls: []string{"restart"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testEnv(t)
			store := testkit.NewMemConfigStore()
			if err := store.Save(context.Background(), tc.saved); err != nil {
				t.Fatal(err)
			}
			sup := &fakeSupervisor{startPID: 93, status: compose.DaemonStatus{Running: true, PID: 90}}
			useRealWizard(t, store, scriptProbe{groups: tc.groups}, sup)
			runCLI(t, append([]string{"setup", "--reconfigure"}, tc.args...)...)
			var got []string
			for _, c := range sup.calls {
				if c != "status" {
					got = append(got, c)
				}
			}
			if strings.Join(got, ",") != strings.Join(tc.wantCalls, ",") {
				t.Fatalf("supervisor calls = %v, want %v", got, tc.wantCalls)
			}
		})
	}
}
