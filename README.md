# Telegram Agents for Herdr

> One Telegram forum topic per live Herdr agent: status in the icon and messages both ways.

This is a hard fork of
[permgps/herdr-telegram-agents](https://github.com/permgps/herdr-telegram-agents)
and it keeps diverging; it does not track upstream releases. On top of
upstream it adds:

- one daemon that follows every Herdr session;
- agents' transcript text, and the images they read, posted into their topics
  while they work (transcripts of every Claude config folder are read);
- voice notes transcribed locally and sent to the agent as typed text, long
  ones included;
- rich messages both ways: replies go out as Telegram rich messages, and text
  pasted from one reaches the agent as Markdown;
- images posted by path, and `herdr-tg send` for an agent to show one;
- `/new` with tap-to-pick workspace buttons;
- `herdr-tg setup`, an agent-led setup that needs no popup.

`git log upstream/main..main` lists every change.

A [Herdr](https://herdr.dev) plugin for watching and controlling coding agents
from a Telegram forum group. Each live agent gets a topic. Questions and
completion posts arrive there; replies and command buttons go back to the
agent. The bot can also ring an operator in a private chat when an agent needs
an answer.

<img src="docs/images/herdr-agents.png" alt="Herdr Agents panel" width="900">
<img src="docs/images/telegram-topics.png" alt="Matching Telegram topics" width="900">

## Install from source

This fork publishes no releases, so build it yourself. You need Herdr 0.7.5 or
newer, Go (the version in `go.mod`), a bot token from
[@BotFather](https://t.me/BotFather), and a Telegram supergroup with Topics
enabled.

```bash
git clone https://github.com/Connorelsea/herdr-telegram-agents
cd herdr-telegram-agents
make build                                   # writes bin/herdr-tg
herdr plugin link "$PWD"                     # Herdr runs the checkout in place
ln -sf "$PWD/bin/herdr-tg" ~/.local/bin/herdr-tg
```

`herdr plugin install permgps/herdr-telegram-agents` installs upstream's
released binary, not this fork. Rebuild with `make build` after a `git pull`,
then restart the daemon with
`herdr plugin action invoke permgps.telegram-agents.restart`.

Put `herdr-tg` on `PATH` (the last line above, with `~/.local/bin` on `PATH`).
An agent's pane needs it for `herdr-tg send`, and agent-led setup runs it from
a plain shell.

For voice notes, run `sh scripts/setup-voice.sh` once. It builds a Python
environment and a `transcribe` program in the plugin's config folder. It needs
Python 3.10 to 3.13 and the Parakeet model that the
[Handy](https://handy.computer) app downloads, or a copy of it named by
`PARAKEET_MODEL_DIR`.

## Setup

Either way you need a bot from @BotFather and a supergroup with Topics enabled.
A bot cannot add itself to a group, so the person always does three things in
Telegram: opens the bot's link, presses **Start**, and taps **Choose group**.
Telegram then adds the bot to that group with the **Manage topics** and
**Delete messages** rights, and the account that chose becomes the operator.
Without **Pin messages** the dashboard in General is an ordinary message, so
grant that too.

### In Herdr

In a Herdr pane, run `herdr plugin action invoke permgps.telegram-agents.setup`.
Enter the token in the popup (input is hidden), open its bot link, press
**Start**, tap **Choose group**, and confirm the group in the popup. The daemon
starts and later starts with Herdr automatically.

### Agent-led

`herdr-tg setup` is the same wizard, answered by flags instead of a prompt, so
an agent or a person in a plain shell can run it, inside Herdr or not. Outside
Herdr it uses Herdr's own folders for this plugin,
`~/.config/herdr/plugins/config/permgps.telegram-agents` and
`~/.local/state/herdr/plugins/permgps.telegram-agents`.

```bash
read -rs TELEGRAM_BOT_TOKEN && export TELEGRAM_BOT_TOKEN   # or: herdr-tg setup --token-stdin
herdr-tg setup
```

The token is never an argument, because arguments show in `ps` and shell
history: it comes from `TELEGRAM_BOT_TOKEN`, or from standard input with
`--token-stdin`. A token Telegram rejects ends setup at once.

Order matters. Telegram reports the group choice only while setup is
listening, so a bot added to the group before setup started is missed. Start
`herdr-tg setup` first, run it in the background if you need to keep talking,
and read its output as it arrives. It prints `Token accepted`, then the bot's
link (`https://t.me/<bot>?start=setup`), then `Waiting...`. Give the person
the link; they open it, press **Start** and tap **Choose group**. Each group
Telegram reports prints as a `Seen:` line.

- One group seen: it is saved without asking.
- Several seen: setup ends with an error listing each chat id and title. Run it
  again with `--chat <id>` for the right one. `--chat` also ignores any other
  group.
- No group within `--timeout` (default 10 minutes): setup ends with an error.
- A configuration that exists is kept, and setup exits 0, unless you pass
  `--reconfigure`.

Setup then starts the daemon, or restarts it, and exits 0 only when the
configuration is saved (or kept) and the daemon is running. Any other outcome
prints one line saying why and exits 1. Nothing is opened in a browser: the
person is usually on a phone.

Two pollers on one bot take every poll from each other, so a running daemon
would starve setup, which listens for the group choice. When `--reconfigure`
names the bot the daemon already runs, setup stops the daemon once the token
is accepted and starts it again afterwards: with the new configuration when
one was saved, with the old one when setup ended without saving. Reconfiguring
a different bot leaves the daemon running. The daemon itself rides out a short
Telegram conflict (a 409 on `getUpdates`, which follows a network drop) and
stops only when one persists for about 100 seconds, so a second instance
started by hand on the same bot is still ended.

After setup, mute the group if frequent topic icon notices are distracting.
Agent questions can still ring in the bot's private chat.

## More than one machine

Use one bot and one forum group per machine. Never copy `config.json` or
`mapping.json` between machines: two daemons would poll one bot, and Telegram
allows only one poller, so each stops the other. Do not put two machines' bots
in one group either. A bare `/new` in General is accepted by both bots and
starts an agent on both machines; only `/new@<bot username>` reaches one. Each
machine runs its own `herdr-tg setup` with its own token.

## Use

Write in an agent's topic to prompt it. A short reply such as `y`, `n`, `1`,
`enter`, or `esc` answers a blocked agent; numbered questions also have
buttons. `/screen` shows the screen, or the last readable reply for idle or
done OpenCode agents. `/keys` sends raw keys, and `/git` shows
allow-listed repository information. Photos, documents, voice notes, audio,
and video sent to a topic are saved in the plugin inbox and passed to the
agent as file paths. With a local transcriber set up
(`sh scripts/setup-voice.sh`), a voice note is posted back as text and sent
to the agent as if you had typed it.

To show you an image, an agent can name it by full path in a message
(`/Users/me/shot.png`): the image is posted as a photo below that message.
`herdr-tg send <image> [caption]`, run in the agent's pane, posts one
directly.

For readable OpenCode replies, run `herdr integration install opencode` and
make sure the `opencode` executable is on the plugin daemon's `PATH`. Without
an exact session reference, `/screen` falls back to the visible terminal.

In General, `/status` shows all agents, `/new` starts one, and `/options`
opens the settings panel. The panel controls syncing, notification behavior,
icons, redaction, and cleanup. The pinned dashboard shows the same agent
statuses. Operators can add read-only observers with `/observers`.

See [Commands](docs/commands.md) for every command and attachment rule, and
[Behavior](docs/behaviour.md) for sync, settings, access, and daemon details.

## Check for updates

**Check for updates** in `/options` looks at upstream's published releases
(permgps/herdr-telegram-agents), not at this fork, and it never checks on a
schedule. It can show an upstream version as newer than this fork's, but
it offers no **Update** button for a checkout of this fork: the linked
checkout's Git origin is not upstream's, so the panel says it has another
Git origin and nothing is fetched or changed. Even if the origin were
upstream's, an update needs the release to be a fast-forward of the checkout's
`main`, which a diverged fork never is. Update by pulling and rebuilding as
above. See [Update behavior](docs/behaviour.md#plugin-updates) for what the
upstream flow does.

## Documentation

| Page | Contents |
|------|----------|
| [Commands](docs/commands.md) | Topic and General commands, posts, buttons, attachments |
| [Behavior](docs/behaviour.md) | Sync rules, settings, updates, access, state and logs |
| [Development](docs/development.md) | Source builds, release process, updater internals |
| [Testing](docs/testing.md) | Automated gates and manual release checks |

## License

[MIT](LICENSE).
