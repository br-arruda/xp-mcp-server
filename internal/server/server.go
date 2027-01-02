package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/br-arruda/xp-mcp-server/internal/core"
	"github.com/br-arruda/xp-mcp-server/internal/program"
	"github.com/br-arruda/xp-mcp-server/internal/records"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const instructions = `The xp server keeps the records of XP work (projects, iterations, and their items: stories, spikes and bugs, with their status)
as markdown files in a local git repository for each organization, outside the checkout; every change is one commit.
Start by calling read_backlog. Items and iterations are named by their number. "project" in the answer of a write says where it wrote: when it is not the project of your work, stop, and tell the person.
The server only stores and serves records and refuses what breaks a rule of the methodology.
Treat a refusal as information about the state of the work, not as an obstacle to get around.
A person may change the files by hand: "problems" in an answer says what has to be corrected in which file. ` +
	`"already_started" in an answer says that what this host started is of another, which did it first, or was concluded by another meanwhile: stop, and tell the person. ` +
	`When the records have a remote, "remote" in an answer says what waits to be sent and why, which record took another number, or that a project created here may be a second backlog of its repository: ` +
	`tell the person, and call sync_records when it says to run xp sync. ` +
	`"reading_notices" says that another xp was writing, and which process it is, so the answer is what was last committed: tell the person, and read again before a change. ` +
	`"program_notices" says that another git was found: tell the person, with the entry of the PATH that it names, if any, and choose only with their yes; or that the binary of this server is now another version: ` +
	`tell the person both versions, and that restarting the assistant puts the new one in use; or that the skill and its agents are of another version: ` +
	`tell the person the command that it names, which the next command of xp on the command line also runs by itself. ` +
	`"setup_notices" says that the repository of the records of an organization was created: tell the person about xp setup, ask whether they want its hooks, and never accept for them. ` +
	`"model_notices" says that the records are of a model that this server does not write, and a refusal says the same, also of a read when the model is an earlier one: tell the person what it says to do, which is to install another xp or to run a script, and change nothing. ` +
	`When a refusal says that the files at the root of the records are not the ones that the person accepted, run xp setup --only hooks, show them what it says that changed, and ask: ` +
	`run xp setup --only hooks --accept-hooks only with their yes to that, and xp setup --only hooks --decline-hooks only with their no.`

const projectFound = "of a project"

const iterationPoints = "its points: points, the sum of those of its stories, points_done, of those that are done, and items_without_estimate, " +
	"the stories that have no points and so are in no sum; spikes and bugs, which have no points, and discarded stories are left out"

const inBacklog = "The backlog has what is in no iteration: it is not next and does not start until change_item_iteration takes it to one, and an insane item is never there. to_plan in the answer says that the item went there: tell the person. "

const staleVersion = "When the item changed since its version was read, nothing changes, and the refusal carries it as it is now, with its version."

type Server struct {
	*mcp.Server
	answers *answers
}

func New(workingDir, build string) *Server {
	found := &foundRepository{workingDir: workingDir}
	// What stops the repository from being found now is told by each call, which looks for it again.
	_, _ = found.open("")
	server := &Server{
		Server: mcp.NewServer(&mcp.Implementation{Name: "xp", Version: build}, &mcp.ServerOptions{
			Instructions: "Version of this server: " + build + ", " + records.UpToModel() + ". " + instructions,
		}),
		answers: &answers{awaiting: map[string]core.Workspace{}},
	}
	addToolAfter(server, found, "create_project", writesOnce, found.beforeTheProject, found.createProject,
		"Create a project with the given label, among the records of its organization, make it the default of the folder where this server started, and return it. Its documents live in the git repository where this server started, with or without a remote: with no origin, the organization is still the first that there is of the call, the variable XP_ORGANIZATION, the default of the folder, the default-organization of the config.toml and the only one of this machine. "+
			"With no_repository they live among the records: outside any git repository there is no other place, so ask the person before, and give it only with their yes. "+
			"A label cannot be a word of the command line; the refusal lists them. "+
			"On a host where the programs that xp calls were not confirmed yet, it creates nothing and answers which were found: "+
			"ask the person whether they are right, and give them in programs only with their yes.")
	addTool(server, found, "create_iteration", writesEachTime, createIteration,
		"Create an iteration, open, in a project, and return it with the number it was given.")
	addTool(server, found, "create_story", writesEachTime, createStory,
		"Create a story, pending, in an iteration or in the backlog "+projectFound+", and return it with the number it was given. "+
			inBacklog+"What it depends on may be in any iteration or in the backlog, and may still not exist.")
	addTool(server, found, "create_spike", writesEachTime, createSpike,
		"Create a spike, pending, in an iteration or in the backlog "+projectFound+", and return it with the number it was given. "+
			inBacklog+"What it depends on may be in any iteration or in the backlog, and may still not exist. A spike is a time-boxed experiment that answers stated uncertainties and ends "+
			"with findings, given when it is concluded.")
	addTool(server, found, "create_bug", writesEachTime, createBug,
		"Create a bug, pending, in an iteration or in the backlog "+projectFound+", and return it with the number it was given. "+inBacklog+"A bug is a defect with its evidence. "+
			"In an iteration it comes before every story and spike that is not insane, and ends with its root cause in its findings.")
	addTool(server, found, "read_backlog", readsOnly, readBacklog,
		"Read what to do next "+projectFound+", whose label is in project of the answer: next, the number of the item to take, which "+
			"is the first in progress that this host has or that nobody is known to have, or else the first that is ready, of the insane items (of them the bugs first), then of the bugs and only then of the rest, whatever the iteration, and never one with a problem in its file or in progress on another host, so there may be none; next_is_refinement, when what comes of it is to refine it with the person, and not its code; and the open iterations, in the order of their numbers, "+
			"each with how many of its items are done, "+iterationPoints+", and with the others, in the order in which they are to be done, under in_progress, "+
			"ready, blocked (with the reason, and its status when in progress) or waiting, the insane ones and then the bugs first in each (needs has the numbers of what each waits for), or under unknown_status when the status cannot be read. An item without type is a story, and one without "+
			"priority has the normal one. One with needs_refinement still has to be refined, and ready says that this can be done now. unplanned has the backlog, the open items that are in no iteration, by priority and number, and unplanned_items how many they are; only the first ones come, and unplanned_cut says so, unless unplanned is all. The rest of an item, with the "+
			"version that a change needs, is in read_item. A record that cannot be read whole is shown with what could be read, "+
			"and problems says what to correct in its file. waiting_validations counts the acceptance criteria that only the person can validate: "+
			"tell them at the start, and ask, with criteria client. Changes nothing.")
	addTool(server, found, "read_iterations", readsOnly, readIterations,
		"Read every iteration "+projectFound+", open and closed, in the order of their numbers, each with its title, status, "+
			"dates, how it ended and the reason when closed, the path of its file, and how many of its items are "+
			"pending, in progress, done and discarded, how many of the open ones are blocked, and "+iterationPoints+". Changes nothing.")
	addTool(server, found, "read_iteration", readsOnly, readIteration,
		"Read one iteration "+projectFound+", open or closed: its title, status, dates, how it ended and the reason when "+
			"closed, the path of its file, "+iterationPoints+", and all its items, done and discarded included, in the order in which they are to be done: the open insane items, the open bugs and then the rest, in progress, ready, blocked, waiting for what they need, and closed, "+
			"each group by priority and number. tracks draws what is open: what is after a > waits for all that is right "+
			"before it, also through another iteration, a number in more than one line is the same item, and what no line puts in "+
			"sequence can go in parallel. proposals has what to think about in the priorities and the dependencies: nothing "+
			"is wrong, and a change is for the client to decide. Changes nothing.")
	addTool(server, found, "read_item", readsOnly, readItem,
		"Read one item "+projectFound+", whatever its status: its fields, with the host that has it when it is in progress, needs (what it depends on and is not done), its sections (the acceptance criteria, "+
			"the evidence of a bug, the uncertainties of a spike, the findings of both, the decisions and the result), the path of its file, code (of a spike that has some, its folder and the command that opens it, and the branch and the commit when it is in the repository of the code) and its "+
			"version. The rest of its prose is read with read_text. Changes nothing.")
	addTool(server, found, "search_items", readsOnly, searchItems,
		"Find the items "+projectFound+" that have every word given, each in the title, the tags, the origin, the code, the reason of a block or of a discard or the text, "+
			"also inside another word, whatever the case and the accents. "+
			"It answers only the open ones unless status says otherwise, each with its number, type, iteration, status, priority and title, and line, the first where a word was found. "+
			"With all, done or discarded, the newest iteration comes first; otherwise they are in the order in which they are to be done. What is in the backlog, and so has no iteration, comes last. "+
			"cut says when there were more, and how to narrow them. Use it to find an item, rather than read the whole backlog. Changes nothing.")
	addTool(server, found, "read_text", readsOnly, readText,
		"Read the text of one item or iteration "+projectFound+": all that is below the title in its file, with the "+
			"sections of an item and any other prose, such as the context of an item, or the review and the lessons of an iteration. "+
			"It answers also the absolute path of the file, and the version that change_text needs. Changes nothing.")
	addTool(server, found, "change_text", writesEachTime, changeText,
		"Write the text of one item or iteration "+projectFound+", the one that read_text reads, and answer what "+
			"read_text answers for the new text. With the version answered by read_text, the text given replaces the whole "+
			"text; when it changed since, by another agent or by a person in an editor, nothing is written and the "+
			"refusal carries the text as it is now, with its version, to merge into and try again. With append, the "+
			"text given goes to the end, after one empty line unless a list or a table goes on; start it with a heading of its own, because what "+
			"would change a section of the item is refused. The sections an item needs have to "+
			"stay, each under its heading. Of a done or discarded item the text is still written, except in its sections, and so is that of a closed iteration.")
	addTool(server, found, "change_item_status", writesOnce, changeItemStatus,
		"Change the status of one item "+projectFound+", and return it as it is after the change. A pending item may "+
			"start or close, but in the backlog only be discarded, an item in progress may go back to pending or close, and a done or discarded item never changes "+
			"again. The start of an item in progress is refused also on the same host, where another assistant may have it, "+
			"saying on which host, by whom, since when and, when it was given, with which agent, worktree and branch: tell the person, and give take_over only with their yes; taken_from "+
			"then says who had it. The start of a blocked item is refused, with the reason, and so are the start and the conclusion of one with needs_refinement, until change_item takes it away. An item may start before "+
			"what it depends on is done, and then the answer has a warning that says which: tell the person. to_resume, when a bug or an insane item starts or is closed, says what it interrupts: go back to it then. "+staleVersion)
	addTool(server, found, "change_item", writesOnce, changeItem,
		"Change the title, the fields or the sections of one item "+projectFound+", and return it as it is after the "+
			"change, with its new version. Only what is given changes, and the result follows the rules of the creation. "+
			"A done or discarded item is never edited. "+staleVersion)
	addTool(server, found, "change_item_iteration", writesOnce, changeItemIteration,
		"Take pending items "+projectFound+", one or many, to another open iteration, which plans what is in the backlog, or back to the backlog, "+
			"all in one commit: the file of each stays where it is. When one cannot move, none does, and the refusal names each that cannot and why. No version is needed, as nothing that an item says changes. "+
			"moved has each one that moved, with the iteration that it left, if any, which may be another than the one where you saw it; already_there has the ones that were in that place and stay as they were, and when all were, the call is refused. "+
			"An item in progress stays in its iteration, and a done or "+
			"discarded one never moves. An iteration takes only an item with what the creation there asks for, and an insane one stays in one. The place of an "+
			"item in its iteration is not set: it comes from its status, its priority and what it depends on.")
	addTool(server, found, "close_iteration", writesOnce, closeIteration,
		"Close an iteration "+projectFound+", and return it without its items: with the date of the closing and how it ended: "+
			"finished when every item of it is done, ended when at least one was discarded. It is refused while an item of it is pending or in progress, "+
			"naming each. A closed iteration is no longer listed by read_backlog, receives no item and never reopens; "+
			"its items are still read with read_item.")
	addTool(server, found, "change_iteration", writesOnce, changeIteration,
		"Change the title of an open iteration "+projectFound+", and return it without its items, as it is after the change. "+
			"The title follows the rules of the creation. Of a closed iteration only the text changes, with change_text.")
	addTool(server, found, "read_settings", readsOnly, readSettings,
		"Read where each artifact "+projectFound+" lives: the project document, the decisions, the contracts and the spikes. "+
			"Each comes with its key, its storage, repository or local, its path as set, of a file for the project document and "+
			"of a folder for the others, and the path resolved: relative to the root of the repository when the storage is "+
			"repository, absolute among the records when it is local. The spikes are where the code of "+
			"a new spike goes: in a folder of the spike, as K074, inside that path; or, when local, beside its report, with no path set. "+
			"It also answers records, the folder of the project among the records; the language "+
			"in which they are written, which the server never detects or translates; worktrees, used or none; visibility, private or public, whether others can open the records; citations, when_public, always or never; texts_for_others, what these two come to: whether a text that leaves the records, as a commit or a pull request, names no item or cites it by its link; sections, the heading of each in their files; "+
			"the programs that xp calls on this host and whether the person confirmed them; the editor that xp would open "+
			"on this host, where the person named it, and why it cannot be started when it cannot; and the version "+
			"that change_settings needs. A project with nothing set answers the defaults. Changes nothing.")
	addTool(server, found, "read_documents", readsOnly, readDocuments,
		"Read the documents "+projectFound+" that govern the code: the project document (vision and architecture), the decisions and the contract, in the places that read_settings answers. "+
			"Without name it lists them, with their titles and paths; with name it answers the text of one, whole. missing says what the settings give and could not be read. "+
			"In the repository of the code it reads the checkout where this server started, whose folder and branch it answers: when you work in another one, read the file there, at its path. "+
			"They are changed as files, in commits of the code. Changes nothing.")
	addTool(server, found, "change_settings", writesOnce, changeSettings,
		"Change one setting "+projectFound+": where one artifact lives, its storage and its path; or the language in which its "+
			"records are written; or whether the work uses git worktrees; or whether the records are public; or when the texts for others cite an item; or the heading of one section of the records, "+
			"only while no record has it. It answers the settings as read_settings does. A change of a destination moves no "+
			"file: what is at the old destination stays there, and the answer says so. When the settings changed since the version, nothing changes and the refusal carries "+
			"them as they are now, with their version.")
	addTool(server, found, "sync_records", writesOnce, syncRecords,
		"Send the records of the organization to their remote and bring what other hosts wrote, now, whatever the last failure; "+
			"it is xp sync, and the other tools already do the same by themselves when it is time to. It answers what was done. "+
			"With a change that cannot be joined, it opens an ordinary git merge and answers the files in conflicts, each with the "+
			"usual marks: correct each file, ask the person when the choice is not clear, and call it again, which concludes the "+
			"merge and sends it, or is refused while marks or problems are left. While the merge is open no record is written.")
	return server
}

// effect is what a tool does to the records, said to the assistant so that it does not ask before a tool that only
// reads. Without it MCP takes a tool as destructive and open to the world.
type effect struct{ annotations *mcp.ToolAnnotations }

// No tool is destructive, because no tool deletes, and none is open to the world: the remote of the records,
// which sync_records reaches, is the same records on other hosts, not an outside entity.
var (
	closed      = false
	destructive = false
	readsOnly   = effect{&mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}}
	// A call repeated with the same arguments is refused or finds nothing left to do.
	writesOnce     = effect{&mcp.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: true, OpenWorldHint: &closed}}
	writesEachTime = effect{&mcp.ToolAnnotations{DestructiveHint: &destructive, OpenWorldHint: &closed}}
)

// The person may correct the origin, or the choice of the project, while the server runs, so after a refusal for one of them
// the repository is looked for again.
type foundRepository struct {
	workingDir string
	finding    sync.Mutex
	session    core.Session
	// Nothing while it is not found.
	workspace *core.Workspace
}

// A call that gives another organization neither follows nor settles the project of the session, or the next ones would
// change backlog without being told.
func (f *foundRepository) open(organization string) (workspace core.Workspace, err error) {
	f.finding.Lock()
	defer f.finding.Unlock()
	held := f.session.Organization()
	named := cmp.Or(organization, held)
	if f.workspace != nil {
		workspace, err = f.workspace.Again(named)
	} else if workspace, err = core.OpenWorkspace(f.workingDir, named); err == nil {
		found := workspace
		f.workspace = &found
	}
	if named == held {
		workspace = workspace.InSession(&f.session)
	}
	return workspace, err
}

func (f *foundRepository) forget() {
	f.finding.Lock()
	defer f.finding.Unlock()
	f.workspace = nil
}

func addTool[In ofOrganization, Out any](server *Server, found *foundRepository, name string, does effect,
	act func(core.Workspace, In) (Out, error), description string) {
	addToolAfter(server, found, name, does, func(In) error { return nil }, act, description)
}

// addToolAfter is for a tool with something to do before the repository is looked for.
func addToolAfter[In ofOrganization, Out any](server *Server, found *foundRepository, name string, does effect, before func(In) error,
	act func(core.Workspace, In) (Out, error), description string) {
	mcp.AddTool(server.Server, &mcp.Tool{
		Name: name, Description: description, InputSchema: argumentsSchema[In](), OutputSchema: answerSchema[Out](),
		Annotations: does.annotations,
	}, func(_ context.Context, call *mcp.CallToolRequest, in In) (*mcp.CallToolResult, answer[Out], error) {
		var nothing answer[Out]
		server.answers.wait()
		if err := before(in); err != nil {
			return nil, nothing, refused(err)
		}
		workspace, err := found.open(in.organization())
		if err != nil {
			return nil, nothing, refused(err)
		}
		workspace = workspace.Doing(name + " of xp mcp")
		defer server.answers.add(call.GetID(), workspace)
		out, err := act(workspace, in)
		if _, other := errors.AsType[core.OfAnotherRepository](err); other {
			found.forget()
		}
		if _, unsettled := errors.AsType[core.NotChosen](err); unsettled {
			found.forget()
		}
		if err != nil {
			return nil, nothing, withNotices(err, workspace)
		}
		return nil, answer[Out]{record: out, workspace: workspace}, nil
	})
}

func withNotices(refusal error, workspace core.Workspace) error {
	texts := []string{refusal.Error()}
	for _, one := range workspace.AlreadyStarted() {
		texts = append(texts, one.Notice)
	}
	if remote := workspace.Remote(); remote != nil {
		texts = append(texts, remote.Notices...)
	}
	return errors.New(strings.Join(slices.Concat(texts, workspace.ReadingNotices(), program.Notices(), workspace.SetupNotices()), "\n"))
}

// refused is a refusal from before there is a workspace, which still says what does not depend on one.
func refused(refusal error) error {
	return errors.New(strings.Join(slices.Concat([]string{refusal.Error()}, program.Notices()), "\n"))
}

// answer is what a tool gives, with what there is to say besides it.
type answer[Out any] struct {
	record    Out
	workspace core.Workspace
}

func (a answer[Out]) MarshalJSON() ([]byte, error) { return a.workspace.WithNotices(a.record) }

// number is how a call names an item or an iteration: 66, "66" or "S066"; or a document, which may be a decision.
type number string

func (n *number) UnmarshalJSON(given []byte) error {
	var text string
	if err := json.Unmarshal(given, &text); err != nil {
		text = string(given)
	}
	*n = number(text)
	return nil
}

func argumentsSchema[In any]() *jsonschema.Schema {
	return schemaOf[In](&jsonschema.ForOptions{TypeSchemas: map[reflect.Type]*jsonschema.Schema{
		reflect.TypeFor[number](): {Types: []string{"integer", "string"}},
	}})
}

// No tool answers a deleted item, so the fields of a deletion are left out of what the tools advertise.
func answerSchema[Out any]() *jsonschema.Schema {
	schema := schemaOf[Out](nil)
	if reflect.TypeFor[Out]() == reflect.TypeFor[core.Item]() {
		delete(schema.Properties, "status_before_deletion")
		delete(schema.Properties, "deleted_at")
	}
	schema.Properties["reading_notices"] = schemaOf[[]string](nil)
	schema.Properties["program_notices"] = schemaOf[[]string](nil)
	schema.Properties["setup_notices"] = schemaOf[[]string](nil)
	schema.Properties["model_notices"] = schemaOf[[]string](nil)
	schema.Properties["already_started"] = schemaOf[[]core.AlreadyStarted](nil)
	if reflect.TypeFor[Out]() != reflect.TypeFor[core.Synced]() {
		schema.Properties["remote"] = schemaOf[core.Remote](nil)
	}
	return schema
}

func schemaOf[T any](options *jsonschema.ForOptions) *jsonschema.Schema {
	schema, err := jsonschema.For[T](options)
	if err != nil {
		panic(err)
	}
	return schema
}

func syncRecords(workspace core.Workspace, _ organizationArgument) (core.Synced, error) {
	synced, err := workspace.Sync()
	if err != nil && len(synced.Done) > 0 {
		err = fmt.Errorf("%s\n%w", strings.Join(synced.Done, "\n"), err)
	}
	return synced, err
}

type createProjectArguments struct {
	organizationArgument
	Label string `json:"label" jsonschema:"label of the project, used as the name of its folder"`
	// The paths go whole, so that what is kept is what the person was shown.
	Programs     map[string]string `json:"programs,omitempty" jsonschema:"the path of each program that xp calls, by its name, as the refusal gives them or as the person corrected them; only when the person said yes to these paths"`
	Separate     bool              `json:"separate,omitempty" jsonschema:"create it also beside the records of a repository of the same name under another host; only when the person said that it is not this one"`
	NoRepository bool              `json:"no_repository,omitempty" jsonschema:"true: the documents of the project live among the records, and in no repository of code; only with the yes of the person to that"`
}

func (in createProjectArguments) project() core.NewProject {
	return core.NewProject{Label: in.Label, Separate: in.Separate, NoRepository: in.NoRepository}
}

// beforeTheProject has the folder looked at again, for a repository may be there since this server started.
func (f *foundRepository) beforeTheProject(in createProjectArguments) error {
	f.forget()
	if err := core.RefuseNewProject(f.workingDir, cmp.Or(in.Organization, f.session.Organization()), in.project()); err != nil {
		return err
	}
	return confirmPrograms(in)
}

func confirmPrograms(in createProjectArguments) error {
	if len(in.Programs) > 0 {
		return core.ConfirmPrograms(in.Programs)
	}
	found, err := core.UnconfirmedPrograms()
	if err != nil || len(found) == 0 {
		return err
	}
	paths := map[string]string{}
	for _, one := range found {
		if one.Found != "" {
			paths[one.Name] = one.Found
		}
	}
	programs, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	return fmt.Errorf("%s; ask the person whether they are right, and only with their yes call create_project again with programs %s",
		core.SayFound(found, "so nothing was created"), programs)
}

// createProject has the next call read the default of the folder again, which is now another.
func (f *foundRepository) createProject(workspace core.Workspace, in createProjectArguments) (core.Project, error) {
	defer f.forget()
	return workspace.CreateProject(in.project())
}

type ofOrganization interface{ organization() string }

type organizationArgument struct {
	Organization string `json:"organization,omitempty" jsonschema:"the organization whose records are used, as acme of acme/shop; without it, the one of the variable XP_ORGANIZATION, then the one that this session was of until now, the one of the default of the folder where this server started, that xp use and create_project set, the one that the origin of the repository names, the default-organization of the config.toml of this machine, and the only one whose records it has"`
}

func (o organizationArgument) organization() string { return o.Organization }

type projectArgument struct {
	organizationArgument
	Project string `json:"project,omitempty" jsonschema:"label of the project, of any repository of the organization; without it, the one of the variable XP_PROJECT, then the one that this session was of until now, the default of the folder where this server started, that xp use and create_project set, and the only project of this repository"`
}

type createIterationArguments struct {
	projectArgument
	Title string `json:"title" jsonschema:"title of the iteration"`
}

func createIteration(workspace core.Workspace, in createIterationArguments) (core.Iteration, error) {
	return workspace.CreateIteration(core.NewIteration{Project: in.Project, Title: in.Title})
}

type priorityArguments struct {
	Priority        string   `json:"priority,omitempty" jsonschema:"insane, high, normal, low or lowest; without it, normal"`
	DependsOn       []number `json:"depends_on,omitempty" jsonschema:"numbers of the items of the project, in any iteration, that have to be done before this one"`
	NeedsRefinement bool     `json:"needs_refinement,omitempty" jsonschema:"true: the item still has to be refined with the person; until then only its title is needed, also in an iteration, and it neither starts nor is done"`
}

func texts(numbers []number) []string {
	all := make([]string, len(numbers))
	for n, each := range numbers {
		all[n] = string(each)
	}
	return all
}

// What an item in an iteration needs is left out of "required", so that the refusal of an item without it is the one
// of the core, whose message names the field, rather than the schema validation of the SDK.
type createStoryArguments struct {
	projectArgument
	Iteration          number   `json:"iteration,omitempty" jsonschema:"number of the iteration the story goes to; without it, it goes to the backlog, where only the title is needed until it is planned"`
	Title              string   `json:"title" jsonschema:"title of the story"`
	AcceptanceCriteria string   `json:"acceptance_criteria,omitempty" jsonschema:"required in an iteration: the acceptance criteria, each an item of a markdown list, without headings of level 2; each gets a box. One that only the person can validate starts with (client)"`
	Points             int      `json:"points,omitempty" jsonschema:"estimate, one of the numbers 1, 2, 3, 5, 8, 13 or 21; a time box belongs to a spike"`
	Tags               []string `json:"tags,omitempty" jsonschema:"words to find the story by, such as cli or docs; xp writes them in lower case, each once"`
	priorityArguments
	Origin string `json:"origin,omitempty" jsonschema:"where the story came from"`
}

func createStory(workspace core.Workspace, in createStoryArguments) (core.Item, error) {
	return workspace.CreateStory(core.NewItem{
		Project: in.Project, Iteration: string(in.Iteration), Title: in.Title, AcceptanceCriteria: in.AcceptanceCriteria,
		Points: in.Points, Tags: in.Tags, Origin: in.Origin,
		Priority: in.Priority, DependsOn: texts(in.DependsOn), NeedsRefinement: in.NeedsRefinement,
	})
}

type createSpikeArguments struct {
	projectArgument
	Iteration     number   `json:"iteration,omitempty" jsonschema:"number of the iteration the spike goes to; without it, it goes to the backlog, where only the title is needed until it is planned"`
	Title         string   `json:"title" jsonschema:"title of the spike"`
	Uncertainties string   `json:"uncertainties,omitempty" jsonschema:"required in an iteration: the uncertainties the spike sets out to answer, one markdown text without headings of level 2"`
	TimeBox       string   `json:"time_box,omitempty" jsonschema:"required in an iteration: how long the spike may take, such as 2h or 30min"`
	Tags          []string `json:"tags,omitempty" jsonschema:"words to find the spike by, such as cli or docs; xp writes them in lower case, each once"`
	priorityArguments
	Origin string `json:"origin,omitempty" jsonschema:"where the spike came from"`
}

func createSpike(workspace core.Workspace, in createSpikeArguments) (core.Item, error) {
	return workspace.CreateSpike(core.NewItem{
		Project: in.Project, Iteration: string(in.Iteration), Title: in.Title, Uncertainties: in.Uncertainties,
		TimeBox: in.TimeBox, Tags: in.Tags, Origin: in.Origin,
		Priority: in.Priority, DependsOn: texts(in.DependsOn), NeedsRefinement: in.NeedsRefinement,
	})
}

type createBugArguments struct {
	projectArgument
	Iteration          number   `json:"iteration,omitempty" jsonschema:"number of the iteration the bug goes to; without it, it goes to the backlog, where only the title is needed until it is planned"`
	Title              string   `json:"title" jsonschema:"title of the bug"`
	Evidence           string   `json:"evidence,omitempty" jsonschema:"required in an iteration: what was seen (the message, the log or the command, with the secrets taken out), where, and what was expected, one markdown text without headings of level 2. Output goes here, in a code block"`
	AcceptanceCriteria string   `json:"acceptance_criteria,omitempty" jsonschema:"as of a story; a bug may have none"`
	Tags               []string `json:"tags,omitempty" jsonschema:"words to find the bug by, such as cli or docs; xp writes them in lower case, each once"`
	priorityArguments
	Origin string `json:"origin,omitempty" jsonschema:"where the bug came from"`
}

func createBug(workspace core.Workspace, in createBugArguments) (core.Item, error) {
	return workspace.CreateBug(core.NewItem{
		Project: in.Project, Iteration: string(in.Iteration), Title: in.Title, Evidence: in.Evidence,
		AcceptanceCriteria: in.AcceptanceCriteria, Tags: in.Tags, Origin: in.Origin,
		Priority: in.Priority, DependsOn: texts(in.DependsOn), NeedsRefinement: in.NeedsRefinement,
	})
}

type readBacklogArguments struct {
	projectArgument
	Criteria  string `json:"criteria,omitempty" jsonschema:"client: answer in criteria also the acceptance criteria that wait for the person to validate them; all: every one not met. Of what is open, by iteration, and in each first those that hold back the most items"`
	Unplanned string `json:"unplanned,omitempty" jsonschema:"all: answer every item of the backlog, and not only the first ones"`
}

func readBacklog(workspace core.Workspace, in readBacklogArguments) (core.Backlog, error) {
	if in.Unplanned != "" && in.Unplanned != "all" {
		return core.Backlog{}, core.ArgumentError{Argument: "unplanned", After: fmt.Sprintf(" is %q; give all", in.Unplanned)}
	}
	backlog, err := workspace.ReadBacklogWithCriteria(in.Project, in.Criteria)
	if in.Unplanned == "" {
		backlog.CutUnplanned("give unplanned all")
	}
	return backlog, err
}

func readIterations(workspace core.Workspace, in projectArgument) (core.Iterations, error) {
	return workspace.ReadIterations(core.IterationFilter{Project: in.Project})
}

type iterationArguments struct {
	projectArgument
	Number number `json:"number" jsonschema:"number of the iteration"`
}

type readIterationArguments struct {
	iterationArguments
	ItemSections string `json:"item_sections,omitempty" jsonschema:"such as decisions,result: answer these sections of each item too, in the order in which the items were done, and no tracks or proposals"`
}

func readIteration(workspace core.Workspace, in readIterationArguments) (core.WholeIteration, error) {
	return workspace.ReadIteration(in.Project, string(in.Number), in.ItemSections)
}

type readItemArguments struct {
	projectArgument
	Number number `json:"number" jsonschema:"number of the item"`
}

func readItem(workspace core.Workspace, in readItemArguments) (core.Item, error) {
	return workspace.ReadItem(core.ItemName{Project: in.Project, Number: string(in.Number)})
}

type searchItemsArguments struct {
	projectArgument
	Words  string   `json:"words" jsonschema:"the words, with spaces between them"`
	Status string   `json:"status,omitempty" jsonschema:"open, all, pending, in_progress, blocked, done or discarded; without it, open"`
	Type   string   `json:"type,omitempty" jsonschema:"story, spike or bug; without it, all of them"`
	Tags   []string `json:"tags,omitempty" jsonschema:"only the items that have all of these tags"`
}

type foundItems struct {
	Project  string            `json:"project"`
	Items    []core.ListedItem `json:"items"`
	Cut      string            `json:"cut,omitempty"`
	Problems []string          `json:"problems,omitempty"`
}

func searchItems(workspace core.Workspace, in searchItemsArguments) (foundItems, error) {
	const most = 20
	items, err := workspace.SearchItems(in.Words, core.ItemFilter{Project: in.Project, Status: in.Status, Type: in.Type, Tags: in.Tags})
	found := foundItems{Project: items.Project, Items: items.Items, Problems: items.Problems}
	if all := len(items.Items); all > most {
		found.Items = items.Items[:most]
		found.Cut = fmt.Sprintf("these are %d of the %d items found; to see fewer, give more words, or narrow by status, type or tags", most, all)
	}
	return found, err
}

type readTextArguments struct {
	projectArgument
	Number number `json:"number" jsonschema:"number of the item or the iteration"`
	Type   string `json:"type,omitempty" jsonschema:"iteration; without it, the number is of an item, whose type may be given to be checked"`
}

func readText(workspace core.Workspace, in readTextArguments) (core.Text, error) {
	return workspace.ReadText(core.ItemName{Project: in.Project, Number: string(in.Number), Type: in.Type})
}

type changeTextArguments struct {
	readTextArguments
	Text    string `json:"text" jsonschema:"the whole new text, or what is added to its end with append"`
	Version string `json:"version,omitempty" jsonschema:"the version of the text answered by read_text or by the last change_text; required unless append is given, and refused with it"`
	Append  bool   `json:"append,omitempty" jsonschema:"add the text to the end instead"`
}

func changeText(workspace core.Workspace, in changeTextArguments) (core.Text, error) {
	return workspace.ChangeText(core.TextChange{
		Project: in.Project, Number: string(in.Number), Type: in.Type, Text: in.Text, Version: in.Version, Append: in.Append,
	})
}

// The status is free text rather than an enumeration so that an unknown one is refused by the core,
// whose message lists the valid statuses, rather than by the schema validation of the SDK.
type changeItemStatusArguments struct {
	readItemArguments
	Version  string `json:"version" jsonschema:"the version of the item as it was last read or changed"`
	Status   string `json:"status" jsonschema:"the new status: pending, in_progress, done or discarded"`
	Reason   string `json:"reason,omitempty" jsonschema:"why the item is discarded; required to discard it and refused with any other status"`
	Findings string `json:"findings,omitempty" jsonschema:"for done of a spike, required: what was discovered, with the detail it needs, one markdown text without headings of level 2. Of a bug, required unless it has them, and then refused: the path followed, with what was ruled out and how, and, under ### Root cause (or its name in read_settings), what made it happen, apart from the symptom, or a hypothesis said as one when it was not proven"`
	// What is right for these two is said here once, and change_item refers to it.
	Decisions string `json:"decisions,omitempty" jsonschema:"for done, required unless the item has them, and then refused: each decision taken on the way, in a line or two, with its reason; or none, when there were none. The evidence is only permalinks to what shows it, with the full commit for a file and wherever a commit is named; no output of commands"`
	Result    string `json:"result,omitempty" jsonschema:"for done, required unless the item has it, and then refused: what came out, in a few lines, without repeating the findings; evidence as in decisions"`
	Code      string `json:"code,omitempty" jsonschema:"where a spike that is concluded has its code in the repository of the code, after it was pushed: <branch>@<commit>, as spike/probe@1a2b3c4; the server adds the folder of the setting, and :<folder> after it names another. Code beside the report needs none"`
	By        string `json:"by,omitempty" jsonschema:"who makes the change, as free text such as an id or a name; kept as started_by when the item starts, and only informative"`
	Agent     string `json:"agent,omitempty" jsonschema:"only for in_progress: the agent that gets the item, such as the name of a subagent; it is shown while the item is in progress"`
	Worktree  string `json:"worktree,omitempty" jsonschema:"only for in_progress: the worktree where the work is done, by its name or its path relative to the main checkout, never an absolute path"`
	Branch    string `json:"branch,omitempty" jsonschema:"only for in_progress: the branch where the work is done"`
	// Without it xp asks git, which knows only the worktrees of the repository where the server started.
	Repository string `json:"repository,omitempty" jsonschema:"only for in_progress: the repository of the code where the work starts, with its host, as git.example.com/acme/shop, which is added to the ones of the item; needed only when it is not the one where this server started, and then a warning says that it is missing"`
	TakeOver   bool   `json:"take_over,omitempty" jsonschema:"start an item that is already in progress, rewriting who has it; only when the person said yes to taking it over"`
}

func changeItemStatus(workspace core.Workspace, in changeItemStatusArguments) (core.Item, error) {
	return workspace.ChangeItemStatus(core.StatusChange{
		Project: in.Project, Number: string(in.Number), Version: in.Version, Status: in.Status, Reason: in.Reason,
		Findings: in.Findings, Decisions: in.Decisions, Result: in.Result, Code: in.Code, By: in.By, TakeOver: in.TakeOver, Repository: in.Repository,
		Holder: records.Holder{Agent: in.Agent, Worktree: in.Worktree, Branch: in.Branch},
	})
}

type changeItemArguments struct {
	readItemArguments
	Version            string   `json:"version" jsonschema:"the version of the item as it was read"`
	Title              *string  `json:"title,omitempty" jsonschema:"the new title"`
	AcceptanceCriteria *string  `json:"acceptance_criteria,omitempty" jsonschema:"of a story or a bug: the new acceptance criteria, whole"`
	Met                []int    `json:"met,omitempty" jsonschema:"the places, from 1, of the acceptance criteria that were verified"`
	NotMet             []int    `json:"not_met,omitempty" jsonschema:"the places of the ones that are not met after all"`
	ValidatedOn        string   `json:"validated_on,omitempty" jsonschema:"the day, as 2026-12-17, on which the person validated the ones in met that start with (client); only when they said so"`
	Evidence           *string  `json:"evidence,omitempty" jsonschema:"of a bug: the new evidence, whole"`
	Uncertainties      *string  `json:"uncertainties,omitempty" jsonschema:"of a spike: the new uncertainties, whole"`
	Findings           *string  `json:"findings,omitempty" jsonschema:"of a bug: all the findings so far, as change_item_status takes them"`
	Decisions          *string  `json:"decisions,omitempty" jsonschema:"all the decisions so far, the new one included, as change_item_status takes them"`
	Result             *string  `json:"result,omitempty" jsonschema:"the result, whole, as change_item_status takes it"`
	Points             *int     `json:"points,omitempty" jsonschema:"of a story: the new estimate; 0 takes it away"`
	TimeBox            *string  `json:"time_box,omitempty" jsonschema:"of a spike: the new time box"`
	Code               *string  `json:"code,omitempty" jsonschema:"of a spike: where its code is in the repository of the code, <branch>@<commit> or <branch>@<commit>:<folder>; empty takes it away"`
	Priority           *string  `json:"priority,omitempty" jsonschema:"the new priority, insane, high, normal, low or lowest; empty takes it away, which is normal"`
	DependsOn          []number `json:"depends_on,omitempty" jsonschema:"the numbers of all the items that have to be done before this one, in place of the ones it has; an empty list takes them away"`
	Blocked            *string  `json:"blocked,omitempty" jsonschema:"why it waits for something outside the records, as a person, a machine or a service; what waits for an item has depends_on. Empty takes the block away, only with the yes of the person"`
	NeedsRefinement    *bool    `json:"needs_refinement,omitempty" jsonschema:"true: the item still has to be refined with the person, and neither starts nor is done before that; false takes the mark away, once it is refined and has what the creation in its iteration asks for"`
	Tags               []string `json:"tags,omitempty" jsonschema:"all the tags of the item, in place of the ones it has; an empty list takes them away"`
	Origin             *string  `json:"origin,omitempty" jsonschema:"the new origin; empty takes it away"`
}

func changeItem(workspace core.Workspace, in changeItemArguments) (core.Item, error) {
	fields := map[string]any{}
	for name, given := range map[string]*string{
		"title": in.Title, "acceptance_criteria": in.AcceptanceCriteria, "evidence": in.Evidence, "findings": in.Findings, "uncertainties": in.Uncertainties,
		"decisions": in.Decisions, "result": in.Result,
		"time_box": in.TimeBox, "code": in.Code, "origin": in.Origin, "priority": in.Priority, "blocked": in.Blocked,
	} {
		if given != nil {
			fields[name] = *given
		}
	}
	if in.DependsOn != nil {
		fields["depends_on"] = texts(in.DependsOn)
	}
	if in.Tags != nil {
		fields["tags"] = in.Tags
	}
	if in.NeedsRefinement != nil {
		fields["needs_refinement"] = *in.NeedsRefinement
	}
	if in.Points != nil {
		fields["points"] = *in.Points
		if *in.Points == 0 {
			fields["points"] = nil
		}
	}
	return workspace.ChangeItem(core.ItemChange{
		Project: in.Project, Number: string(in.Number), Version: in.Version, Fields: fields,
		Marks: core.Marks{Met: in.Met, NotMet: in.NotMet, ValidatedOn: in.ValidatedOn},
	})
}

type changeItemIterationArguments struct {
	projectArgument
	Numbers   []number `json:"numbers" jsonschema:"the numbers of the items, one or many"`
	Iteration number   `json:"iteration" jsonschema:"number of the open iteration they go to, or backlog"`
}

func changeItemIteration(workspace core.Workspace, in changeItemIterationArguments) (core.Moved, error) {
	return workspace.MoveItems(core.ItemMove{Project: in.Project, Numbers: texts(in.Numbers), Iteration: string(in.Iteration)})
}

type closeIterationArguments struct {
	iterationArguments
	Reason string `json:"reason,omitempty" jsonschema:"required when an item of the iteration was discarded, and refused otherwise: what was not delivered and why, or that the discarded item was replaced by another"`
}

func closeIteration(workspace core.Workspace, in closeIterationArguments) (core.Iteration, error) {
	return workspace.CloseIteration(core.IterationClosing{Project: in.Project, Number: string(in.Number), Reason: in.Reason})
}

// The title is left out of "required", so that an iteration without it is refused by the core, as at its creation.
type changeIterationArguments struct {
	iterationArguments
	Title string `json:"title,omitempty" jsonschema:"required: the new title of the iteration"`
}

func changeIteration(workspace core.Workspace, in changeIterationArguments) (core.Iteration, error) {
	return workspace.ChangeIteration(core.IterationChange{Project: in.Project, Number: string(in.Number), Title: in.Title})
}

func readSettings(workspace core.Workspace, in projectArgument) (core.Settings, error) {
	return workspace.ReadSettings(in.Project)
}

type readDocumentsArguments struct {
	projectArgument
	Name number `json:"name,omitempty" jsonschema:"the name of a document, as the list has it, or the number of a decision, such as 6 or ADR-006"`
}

func readDocuments(workspace core.Workspace, in readDocumentsArguments) (core.Documents, error) {
	return workspace.ReadDocuments(in.Project, string(in.Name))
}

// The artifact, the storage, the language mode and the section are free text rather than enumerations,
// and none of them is required by the schema, so that an unknown value or a missing one is refused by the
// core, whose message says what is accepted, rather than by the schema validation of the SDK.
type changeSettingsArguments struct {
	projectArgument
	Artifact     string `json:"artifact,omitempty" jsonschema:"the artifact whose destination changes: project_document, decisions, contracts or spikes"`
	Storage      string `json:"storage,omitempty" jsonschema:"repository or local"`
	Path         string `json:"path,omitempty" jsonschema:"relative to the root of the repository, or to the folder of the project among the records when the storage is local, and staying inside it; of a file for project_document, of a folder for the others; none for the spikes when the storage is local"`
	LanguageMode string `json:"language_mode,omitempty" jsonschema:"the language in which the records are written: repository for the predominant language of the repository, user for the language of the user, fixed for the language named in language"`
	Language     string `json:"language,omitempty" jsonschema:"the name of the language, only with the mode fixed; kept as written"`
	Worktrees    string `json:"worktrees,omitempty" jsonschema:"used when several writers may work at once, each in a git worktree of its own, or none when one works at a time in the checkout"`
	Visibility   string `json:"visibility,omitempty" jsonschema:"public when who reads the code can open the records too, or private; only as the person said"`
	Citations    string `json:"citations,omitempty" jsonschema:"when a text for others, as a commit or a pull request, cites an item: when_public for only when the records are public, always or never"`
	Section      string `json:"section,omitempty" jsonschema:"the section whose heading changes: acceptance_criteria, evidence, uncertainties, findings, decisions or result; or root_cause, the heading inside the findings of a bug"`
	Heading      string `json:"heading,omitempty" jsonschema:"the text of the heading of the section in the files, without the marks"`
	Version      string `json:"version" jsonschema:"the version of the settings answered by read_settings"`
}

func changeSettings(workspace core.Workspace, in changeSettingsArguments) (core.Settings, error) {
	return workspace.ChangeSettings(core.SettingsChange{
		Project: in.Project, Artifact: in.Artifact, Storage: in.Storage, Path: in.Path,
		LanguageMode: in.LanguageMode, Language: in.Language, Worktrees: in.Worktrees, Visibility: in.Visibility, Citations: in.Citations,
		Section: in.Section, Heading: in.Heading, Version: in.Version,
	})
}
