package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/permgps/herdr-telegram-agents/internal/domain"
)

// defaultSetupTimeout is how long `herdr-tg setup` waits for the group choice.
const defaultSetupTimeout = 10 * time.Minute

const setupUsage = `usage: herdr-tg setup [--reconfigure] [--token-stdin] [--chat <id>] [--timeout <duration>]

Agent-led setup: the same wizard as the setup popup, answered by flags
instead of a person at a prompt, so it runs in a plain shell, outside Herdr.
Without HERDR_PLUGIN_CONFIG_DIR and HERDR_PLUGIN_STATE_DIR it uses Herdr's
folders for this plugin (~/.config/herdr/plugins/config/permgps.telegram-agents
and ~/.local/state/herdr/plugins/permgps.telegram-agents).

The bot token comes from the TELEGRAM_BOT_TOKEN environment variable, or from
standard input with --token-stdin; never from an argument. A rejected token
ends setup at once.

Setup prints the bot's link, then waits for the person to open it, press
Start and tap "Choose group". Start setup first: Telegram reports that choice
only while setup is listening, so a bot added to the group earlier is missed.
One group seen is saved without asking. Several seen end setup with their
chat ids and titles, unless --chat names one. Then the daemon is started, or
restarted. Exit 0 means the configuration is saved (or kept) and the daemon
is running.

  --reconfigure      replace an existing configuration (default: keep it)
  --token-stdin      read the bot token from standard input
  --chat <id>        accept only this group's chat id
  --timeout <time>   give up when no group was chosen in time (default 10m)`

// flagUI answers the wizard from flags instead of a person. Every line the
// wizard prints goes out as a plain line for the agent running it.
type flagUI struct {
	out         io.Writer
	token       func() (string, error)
	reconfigure bool
	tokenAsked  bool
}

var _ domain.SetupUI = (*flagUI)(nil)

func (u *flagUI) Print(text string) { fmt.Fprintln(u.out, text) }

// OpenLink never opens anything: the person is usually on a phone. The
// wizard prints the link whether or not this succeeds.
func (u *flagUI) OpenLink(string) error { return errors.New("not opened: agent-led setup") }

func (u *flagUI) Ask(prompt string) (string, error) {
	return "", fmt.Errorf("setup needs an answer to %q that no flag gives", prompt)
}

// AskSecret hands over the token once. A second ask means the wizard did
// not accept the first, and there is no person to ask again.
func (u *flagUI) AskSecret(string) (string, error) {
	if u.tokenAsked {
		return "", errors.New("the bot token was not accepted")
	}
	u.tokenAsked = true
	return u.token()
}

// Confirm answers the reconfigure question from --reconfigure and agrees to
// save: the group was already limited by --chat or is the only one seen.
func (u *flagUI) Confirm(prompt string) (bool, error) {
	if prompt == domain.ReconfigurePrompt {
		return u.reconfigure, nil
	}
	return true, nil
}

// Choose is reached only when several groups were seen and --chat did not
// name one; the agent gets the list to pick from.
func (u *flagUI) Choose(_ string, options []string) (int, error) {
	return 0, fmt.Errorf("several groups were chosen; run setup again with --chat <id> for one of them:\n  %s",
		strings.Join(options, "\n  "))
}

// runSetup is `herdr-tg setup`: the setup wizard driven by flags, then the
// daemon started or restarted the way the setup popup does.
func runSetup(rc *runContext, args []string) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	reconfigure := fs.Bool("reconfigure", false, "")
	tokenStdin := fs.Bool("token-stdin", false, "")
	chat := fs.Int64("chat", 0, "")
	timeout := fs.Duration("timeout", defaultSetupTimeout, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(rc.stdout, setupUsage)
			return exitOK
		}
		fmt.Fprintf(rc.stderr, "herdr-tg setup: %v\n\n%s\n", err, setupUsage)
		return exitUsage
	}
	if fs.NArg() != 0 || *timeout <= 0 {
		fmt.Fprintf(rc.stderr, "herdr-tg setup: unexpected arguments or timeout\n\n%s\n", setupUsage)
		return exitUsage
	}

	env, err := wire.setupEnv()
	if err != nil {
		fmt.Fprintf(rc.stderr, "herdr-tg setup: %v\n", err)
		return exitError
	}
	// A machine that never ran the plugin has neither folder yet.
	for _, dir := range []string{env.ConfigDir, env.StateDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fmt.Fprintf(rc.stderr, "herdr-tg setup: %v\n", err)
			return exitError
		}
	}
	// The daemon this command starts inherits our environment and needs
	// these two, which a shell outside Herdr does not have.
	for k, v := range map[string]string{"HERDR_PLUGIN_CONFIG_DIR": env.ConfigDir, "HERDR_PLUGIN_STATE_DIR": env.StateDir} {
		if err := os.Setenv(k, v); err != nil {
			fmt.Fprintf(rc.stderr, "herdr-tg setup: %v\n", err)
			return exitError
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	wctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	log := rc.log
	if flog, closer, err := wire.fileLogger(env, ""); err != nil {
		rc.log.Warn("setup: file log unavailable", slog.String("err", err.Error()))
	} else {
		defer closer.Close()
		log = flog.With(slog.String("component", "setup"))
	}

	ui := &flagUI{out: rc.stdout, reconfigure: *reconfigure, token: func() (string, error) {
		return readSetupToken(rc.stdin, *tokenStdin)
	}}
	sup := wire.buildSupervisor(env, rc.log)
	cfg, saved, err := withHold(wire.buildSetup(env, ui, log, *chat), sup, ui, log).Run(wctx)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		fmt.Fprintf(rc.stderr, "herdr-tg setup: no group was chosen within %s; nothing was changed\n", *timeout)
		return exitError
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(rc.stderr, "herdr-tg setup: interrupted; nothing was changed")
		return exitError
	case err != nil:
		fmt.Fprintf(rc.stderr, "herdr-tg setup: %v\n", err)
		return exitError
	}

	actx, acancel := context.WithTimeout(ctx, actionTimeout)
	defer acancel()
	if !saved && sup.Status().Running {
		// The configuration was kept and the daemon runs it: nothing to restart.
		fmt.Fprintf(rc.stdout, "Daemon already running (pid %d) for group %q.\n", sup.Status().PID, cfg.ChatTitle)
		return exitOK
	}
	msg, err := startOrRestartDaemon(actx, sup, cfg)
	if err != nil {
		fmt.Fprintf(rc.stderr, "herdr-tg setup: %s\n", msg)
		return exitError
	}
	fmt.Fprintln(rc.stdout, msg)
	return exitOK
}

// readSetupToken reads the bot token from standard input (--token-stdin) or
// from TELEGRAM_BOT_TOKEN. It is asked for only when the wizard needs one.
func readSetupToken(stdin io.Reader, fromStdin bool) (string, error) {
	var token string
	if fromStdin {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read the token from standard input: %w", err)
		}
		token = line
	} else {
		token = os.Getenv("TELEGRAM_BOT_TOKEN")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("no bot token: set TELEGRAM_BOT_TOKEN or pass --token-stdin and write the token to standard input")
	}
	return token, nil
}
