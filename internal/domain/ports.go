package domain

import (
	"context"
	"time"
)

// ScreenSource selects which text `agent.read` returns.
type ScreenSource string

const (
	// ScreenVisible is what the user sees on the terminal right now.
	ScreenVisible ScreenSource = "visible"
	// ScreenRecent is the visible screen plus recent scrollback.
	ScreenRecent ScreenSource = "recent"
	// ScreenDetection is the region Herdr used to detect the agent status.
	ScreenDetection ScreenSource = "detection"
)

// Screen is a snapshot of an agent's terminal text.
type Screen struct {
	Text      string
	Revision  int64
	Truncated bool
}

// NotifySound selects the sound for a Herdr desktop notification.
type NotifySound string

const (
	NotifySoundNone    NotifySound = "none"
	NotifySoundDefault NotifySound = "default"
)

// HerdrGateway is the port to the Herdr socket API. Every call takes a
// context and returns ErrAgentGone when the target no longer exists.
type HerdrGateway interface {
	// ListAgents returns every agent Herdr currently tracks.
	ListAgents(ctx context.Context) ([]Agent, error)
	// ReadScreen returns up to lines of terminal text for the agent.
	ReadScreen(ctx context.Context, target string, source ScreenSource, lines int) (Screen, error)
	// ReadLimit is how many lines Herdr can serve for the pane from what it
	// holds (visible rows plus its own scrollback). A deeper ReadScreen
	// makes Herdr scroll the application to recover older lines, which the
	// user sees as the pane jumping. ok is false when Herdr reports no limit.
	ReadLimit(ctx context.Context, target string) (lines int, ok bool)
	// Prompt types text into the agent and submits it.
	Prompt(ctx context.Context, target, text string) error
	// SendKeys sends raw key names such as "enter" or "escape".
	SendKeys(ctx context.Context, target string, keys []string) error
	// SendText types literal text into the pane without pressing enter. It
	// is used only after Prompt was refused with ErrAgentBlocked.
	SendText(ctx context.Context, paneID, text string) error
	// Rename sets the agent name; nil clears it back to the default.
	Rename(ctx context.Context, target string, name *string) error
	// RenameTab sets the label of the tab holding the agent; a tab always
	// has a label, so there is no clearing.
	RenameTab(ctx context.Context, tabID, label string) error
	// Focus brings the agent's pane to the front in Herdr.
	Focus(ctx context.Context, target string) error
	// Notify shows a desktop notification through Herdr.
	Notify(ctx context.Context, title, body string, sound NotifySound) error
	// Events streams HerdrEvent values until the gateway is closed.
	Events() <-chan Event
	// WatchPanes replaces the set of panes whose status changes are streamed.
	WatchPanes(ctx context.Context, paneIDs []string) error
	// ListWorkspaces returns every workspace Herdr shows, with its label.
	ListWorkspaces(ctx context.Context) ([]Workspace, error)
	// CreateTab creates an unfocused tab in the workspace with Herdr's
	// default cwd and label and returns it with its root pane.
	CreateTab(ctx context.Context, workspaceID string) (Tab, error)
	// StartAgent starts an agent of kind in a pane sitting at its shell
	// prompt and waits up to timeout (clamped into StartAgentMinTimeout ..
	// StartAgentMaxTimeout) for it to be ready; the returned Agent carries
	// the pane and tab ids.
	StartAgent(ctx context.Context, name, kind, paneID string, timeout time.Duration) (Agent, error)
	// ClosePane closes the pane; a pane that is already gone is
	// ErrAgentGone.
	ClosePane(ctx context.Context, paneID string) error
}

// Bounds of the StartAgent timeout; Herdr's agent.start accepts
// timeout_ms between 3001 and 300000.
const (
	StartAgentMinTimeout = 3001 * time.Millisecond
	StartAgentMaxTimeout = 300 * time.Second
)

// Reply is an agent's last message taken from its own transcript. Text is
// the raw Markdown as the agent wrote it. Source names the file it came
// from, for logs only. Age is how long ago that file was last written and
// Written the moment it was (zero when unknown). Exact is true when Source
// is the agent's own session transcript, named by the session id Herdr
// reports; false when it was the newest file of the agent's directory, a
// guess that a file written before the turn started proves wrong. Meta is
// what the transcript says about the turn that produced Text; every field
// may be empty.
type Reply struct {
	Text    string
	Source  string
	Age     time.Duration
	Written time.Time
	Exact   bool
	Meta    TurnMeta
}

// TurnMeta is what an agent's transcript records about one turn: the
// model that answered, when the turn started (the operator's prompt) and
// ended (the newest assistant record), the files it edited and how many
// output tokens it wrote. Every field may be empty; Line renders whatever
// is known.
type TurnMeta struct {
	Model        string
	Started      time.Time
	Ended        time.Time
	Files        []string
	OutputTokens int
}

// ImageFiles reads the image files agents name by path (see ImagePaths).
// ReadImage expands a leading "~/" to the home directory and fails for a
// missing file, one that is not a regular file, one without an image
// extension and one too large to post.
type ImageFiles interface {
	ReadImage(ctx context.Context, path string) (ImageFile, error)
}

// ReplySource finds the last reply of an agent outside Herdr, in the
// agent's own session transcript. It returns ErrNoReply, wrapped with the
// reason, whenever nothing usable exists; the caller then falls back to
// the screen.
type ReplySource interface {
	LastReply(ctx context.Context, agent Agent) (Reply, error)
}

// ProgressText is one text part the agent wrote to its transcript while
// working, or one image a tool returned to it, in file order. Written is
// the record's timestamp. Exactly one of Text and Image is set.
type ProgressText struct {
	Text    string
	Image   *ProgressImage
	Written time.Time
}

// ProgressImage is an image a tool returned to the agent, such as a
// screenshot Claude Code read, with the bytes the agent saw. Name is the
// file's base name for a Read, else the tool's name.
type ProgressImage struct {
	Name      string
	MediaType string
	Data      []byte
}

// ProgressSource follows an agent's own session transcript while it works.
// It only answers for an agent whose exact session is known
// (Agent.SessionID); a guess between the sessions of one directory could
// post another pane's work into the topic.
type ProgressSource interface {
	// ProgressTranscript returns the path of the agent's transcript and
	// its current size. ErrNoReply, wrapped with the reason, means the
	// agent has no transcript this source can follow.
	ProgressTranscript(ctx context.Context, agent Agent) (path string, size int64, err error)
	// ProgressSince returns the assistant text parts of the main
	// conversation written after offset, and the offset just past the last
	// complete line read, where the next call starts.
	ProgressSince(ctx context.Context, path string, offset int64) ([]ProgressText, int64, error)
}

// Button is one inline button under a bot message. Text is what the
// operator sees; Data comes back verbatim in ButtonPressed and must stay
// within Telegram's 64-byte limit. Buttons with the same non-zero Row share
// one keyboard row; Row 0 means "a row of its own", which keeps the
// one-button-per-row callers unchanged.
type Button struct {
	Text string
	Data string
	Row  int
}

// Outgoing is one message for the forum group. ThreadID 0 addresses the
// General topic. Code renders the text as a code block; HTML sends it as
// ready HTML the caller has escaped (used for links); Markdown is raw
// Markdown the adapter splits on fence boundaries and renders to Telegram
// HTML. The three are exclusive; when several are set Code wins, then
// HTML. MaxParts caps how many message parts a long text becomes (0 =
// unlimited); the last kept part ends with a trailer naming the dropped
// characters. ReplyTo quotes the operator message with that id when
// non-zero. Notify sends the message with a sound; everything else is
// silent. Buttons, when set, are attached to the last message part as an
// inline keyboard, one button per row. ForceReply asks the operator's
// client to open the reply box for this message (Telegram's force_reply,
// selective); it is ignored when Buttons are set. Footer is one line of
// plain text the adapter escapes and appends after the last part, outside
// any code block and outside the fold; empty means none. Fold is a line
// count: a part with more lines than this is sent collapsed (Telegram's
// expandable quote), 0 never folds.
type Outgoing struct {
	ThreadID   int
	Text       string
	Code       bool
	HTML       bool
	Markdown   bool
	MaxParts   int
	ReplyTo    int
	Notify     bool
	Buttons    []Button
	ForceReply bool
	Footer     string
	Fold       int
}

// Document is one file for the forum group, sent silently as a single
// message. ThreadID 0 addresses the General topic. Name is the file name
// the operator sees; Caption is plain text under the file. ReplyTo quotes
// the operator message with that id when non-zero.
type Document struct {
	ThreadID int
	Name     string
	Data     []byte
	Caption  string
	ReplyTo  int
}

// TelegramGateway is the port to the Telegram forum group.
type TelegramGateway interface {
	// CreateTopic creates a topic named for the label with the status icon.
	CreateTopic(ctx context.Context, name string, status Status) (Topic, error)
	// EditTopic applies a partial update; an empty patch is a no-op.
	EditTopic(ctx context.Context, threadID int, patch TopicPatch) error
	// CloseTopic closes the topic so it stays readable but rejects writes.
	CloseTopic(ctx context.Context, threadID int) error
	// ReopenTopic reopens a closed topic.
	ReopenTopic(ctx context.Context, threadID int) error
	// DeleteTopic deletes the topic with all its messages; needs the
	// can_delete_messages right. A topic that is already gone is
	// ErrTopicGone.
	DeleteTopic(ctx context.Context, threadID int) error
	// Send posts a message into a topic, or into General when ThreadID is
	// 0; long text is split into several messages. It returns the id of
	// the last message sent (the one carrying Buttons), 0 on error.
	Send(ctx context.Context, out Outgoing) (int, error)
	// SendDirect posts a message into the private chat with the user
	// (Text, Code, HTML, Markdown, Notify and Buttons as in Send; ThreadID
	// and ReplyTo are ignored) and returns the id of the last message sent.
	// A chat the bot may not write to, because the user never pressed
	// Start or blocked the bot, is ErrForbidden.
	SendDirect(ctx context.Context, userID int64, out Outgoing) (int, error)
	// ProbeDirect checks whether the bot may write to the private chat of
	// the user without sending anything visible (a "typing" chat action);
	// a closed chat is ErrForbidden.
	ProbeDirect(ctx context.Context, userID int64) error
	// Pin pins a message in the group silently; needs the
	// can_pin_messages right, otherwise ErrForbidden. A message that no
	// longer exists is ErrMessageGone.
	Pin(ctx context.Context, messageID int) error
	// Unpin removes the pin from a message; unpinning a message that is
	// not pinned is a success.
	Unpin(ctx context.Context, messageID int) error
	// DeleteMessage deletes one of the bot's messages; a message that is
	// already gone is ErrMessageGone.
	DeleteMessage(ctx context.Context, messageID int) error
	// EditButtons replaces the inline keyboard of a bot message; an empty
	// slice removes it.
	EditButtons(ctx context.Context, messageID int, buttons []Button) error
	// AnswerButton closes the spinner of a pressed button with a short
	// toast; callbackID comes from ButtonPressed.
	AnswerButton(ctx context.Context, callbackID, text string) error
	// EditText replaces the text and the inline keyboard of a bot message
	// in one call; an empty buttons slice removes the keyboard. Editing to
	// the same content is a success.
	EditText(ctx context.Context, messageID int, text string, html bool, buttons []Button) error
	// EditMarkdown replaces the text of a bot message with Markdown
	// rendered the way Send renders Outgoing.Markdown; a text Telegram
	// rejects as markup is edited in once more as a code block. The text
	// must fit one message; a longer one is cut.
	EditMarkdown(ctx context.Context, messageID int, text string) error
	// SetStatusIcons replaces the emoji used for topic icons from now on;
	// safe to call from any goroutine. The default table is in force until
	// the first call.
	SetStatusIcons(icons StatusIcons)
	// SetNoticeDelay says what happens to the bot's own topic notices
	// (icon and name edits, close, reopen, the dashboard pin) that arrive
	// after the call: deleted after delay when del is true, kept when it
	// is false. Notices already waiting keep their delay. Safe to call
	// from any goroutine.
	SetNoticeDelay(delay time.Duration, del bool)
	// SetRichMarkdown says whether Markdown posts and edits made after the
	// call go out as rich messages (native tables, headings and lists) or
	// rendered to HTML. Safe to call from any goroutine.
	SetRichMarkdown(on bool)
	// SetAccess replaces the allow-lists for updates that arrive after the
	// call: operators drive the agents, observers may only read and use
	// /status and /help in General. Safe to call from any goroutine.
	SetAccess(operators, observers []int64)
	// IconPack lists the emoji of the free topic-icon pack in Telegram's
	// order, cached at connect; nil when the pack is unknown.
	IconPack() []string
	// SendDocument uploads one file into a topic, or into General when
	// ThreadID is 0, as a single silent message.
	SendDocument(ctx context.Context, doc Document) error
	// SendPhoto posts one image into a topic as a single silent message,
	// as a compressed photo when Telegram accepts its size and shape and as
	// an image file otherwise. Name is the file name; Caption is plain text.
	SendPhoto(ctx context.Context, photo Document) error
	// React puts one emoji reaction on the operator's message; threadID is
	// informational, Telegram addresses reactions by message id.
	React(ctx context.Context, threadID, messageID int, emoji string) error
	// Rights reports whether the chat is a forum and the bot may manage
	// its topics and delete messages; the daemon checks it on start and
	// after RightsChanged.
	Rights(ctx context.Context) (Rights, error)
	// Download fetches the bytes of a file an operator sent (getFile and
	// the file endpoint). A file larger than max, before or during the
	// download, is ErrFileTooBig. Not subject to the message rate limit.
	Download(ctx context.Context, fileID string, max int64) ([]byte, error)
	// Events streams TopicMessage, TopicAttachment, ButtonPressed,
	// GeneralCommand, TopicRenamed, TopicClosed, TopicReopened and
	// RightsChanged values until the gateway is closed.
	Events() <-chan Event
}

// InboxStore keeps the files operators send to topics on this machine.
type InboxStore interface {
	// Save writes data under a file name derived from name (made unique
	// when taken) and returns the absolute path of the file.
	Save(ctx context.Context, name string, data []byte) (string, error)
	// Sweep deletes inbox files not modified for olderThan and returns how
	// many it removed.
	Sweep(ctx context.Context, olderThan time.Duration) (int, error)
}

// Transcriber turns a saved voice note into text. Transcribe returns the
// transcript of the audio file at path, trimmed; ErrTranscriberMissing when
// no transcriber is set up on this machine, and context.DeadlineExceeded
// when the transcriber's timeout passed.
type Transcriber interface {
	Transcribe(ctx context.Context, path string) (string, error)
}

// GitResult is what a git run printed. Output is stdout with trailing
// whitespace trimmed; Truncated is set when the runner's cap cut it.
type GitResult struct {
	Output    string
	Truncated bool
}

// GitRunner runs read-only git commands for /git. Run executes git with
// args (the argv after "git", from GitSpec) in dir; a directory outside a
// repository is ErrNotRepository, a missing binary ErrGitMissing, a
// non-zero exit an error carrying the trimmed stderr, and the runner's
// timeout surfaces as context.DeadlineExceeded.
type GitRunner interface {
	Run(ctx context.Context, dir string, args []string) (GitResult, error)
}

// Rights is the bot's standing in the configured chat.
type Rights struct {
	IsForum         bool
	IsAdmin         bool
	CanManageTopics bool
	// CanDeleteMessages lets the gateway remove the "changed the topic
	// icon" notices its own edits cause; without it they stay, nothing
	// else is affected.
	CanDeleteMessages bool
	// CanPinMessages lets the daemon pin the dashboard in General; without
	// it the dashboard is an ordinary message that scrolls away.
	CanPinMessages bool
}

// ConfigStore persists the plugin configuration. Load returns
// ErrNotConfigured when nothing has been saved yet.
type ConfigStore interface {
	Load(ctx context.Context) (Config, error)
	Save(ctx context.Context, cfg Config) error
}

// OptionsStore persists the operator-editable options. A missing file
// yields DefaultOptions, not an error.
type OptionsStore interface {
	Load(ctx context.Context) (Options, error)
	Save(ctx context.Context, o Options) error
}

// MappingStore persists the agent-to-topic mapping. A missing file yields
// an empty mapping, not an error.
type MappingStore interface {
	Load(ctx context.Context) (*Mapping, error)
	Save(ctx context.Context, m *Mapping) error
}

// GroupInfo is what the doctor learns about the configured group.
type GroupInfo struct {
	Title  string
	Rights Rights
}

// TelegramInspector is the light Telegram client of the doctor and
// send-test actions: single calls with no polling and no webhook change,
// so it never disturbs a running daemon.
type TelegramInspector interface {
	// Identity is getMe.
	Identity(ctx context.Context) (BotIdentity, error)
	// Group reads the chat title, whether it is a forum and the bot's
	// rights in it.
	Group(ctx context.Context) (GroupInfo, error)
	// SendTest posts text into General with a notification and returns
	// the message id.
	SendTest(ctx context.Context, text string) (int, error)
	// ProbeDirect checks whether the bot may write to the user's private
	// chat without sending anything visible; a closed chat is
	// ErrForbidden.
	ProbeDirect(ctx context.Context, userID int64) error
}

// HerdrInfo is what the Herdr socket answers to a ping.
type HerdrInfo struct {
	Version  string
	Protocol int
}

// HerdrProber pings the Herdr socket without starting an event stream.
type HerdrProber interface {
	Ping(ctx context.Context) (HerdrInfo, error)
}

// PaneOpener opens one of the plugin's manifest panes through Herdr.
type PaneOpener interface {
	OpenPane(ctx context.Context, pluginID, entrypoint string) error
}

// IdleSource reports how long the machine's keyboard and mouse have been
// untouched; presence tracking calls it every few seconds. A platform
// without a source returns ErrIdleUnsupported on every call.
type IdleSource interface {
	Idle(ctx context.Context) (time.Duration, error)
}

// Clock abstracts time so the application layer is testable without sleeping.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

// ReleaseSource discovers published releases and verifies the host asset's
// checksum entry before an update can be offered.
type ReleaseSource interface {
	Latest(ctx context.Context, installed Version) (Release, bool, error)
	Checksum(ctx context.Context, release Release) (string, error)
	Manifest(ctx context.Context, release Release) (ReleaseManifest, error)
}

// PluginInstallation is Herdr's registration plus independently read local
// versions. Source metadata is kept separate from the running daemon version.
type PluginInstallation struct {
	Root, ManifestVersion, BinaryVersion, RunningVersion  string
	SourceKind, Owner, Repo, RequestedRef, ResolvedCommit string
	ManagedPath                                           string
	Running                                               bool
}

// InstallationReader reads Herdr's authoritative plugin registration and
// the current root's manifest and executable without modifying either.
type InstallationReader interface {
	ReadInstallation(ctx context.Context) (PluginInstallation, error)
}

// CheckoutState describes a linked checkout at the selected release.
type CheckoutState struct {
	Branch, Origin, Commit, TargetCommit string
	Dirty, FastForward                   bool
}

// CheckoutInspector reads Git metadata and fetches the exact release tag
// before deciding whether a local link can fast-forward safely.
type CheckoutInspector interface {
	InspectCheckout(ctx context.Context, root, tag string) (CheckoutState, error)
}

// UpdateJobStore and UpdateLock keep one durable update transaction across
// daemon handoff. The lock lives outside the checkout being replaced.
type UpdateJobStore interface {
	Load(ctx context.Context) (UpdateJob, error)
	Save(ctx context.Context, job UpdateJob) error
	Recover(ctx context.Context, workerAlive bool) (UpdateJob, error)
}

type UpdateLock interface {
	Acquire() error
	Active() bool
	Release() error
}

// UpdateInstaller performs bounded installation commands and backup/restore.
// It does not start a Telegram poller or decide whether a job succeeded.
type UpdateInstaller interface {
	Backup(ctx context.Context, job UpdateJob) (UpdateJob, error)
	Install(ctx context.Context, job UpdateJob) error
	Verify(ctx context.Context, job UpdateJob, root string) error
	Rollback(ctx context.Context, job UpdateJob) error
}

// UpdateNotifier edits the already-created General panel message. Repeating
// the same edit after a crash cannot create a duplicate completion message.
type UpdateNotifier interface {
	EditUpdate(ctx context.Context, messageID int, text string) error
}
