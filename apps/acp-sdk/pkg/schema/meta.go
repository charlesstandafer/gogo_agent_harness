package schema

// ProtocolVersion is the ACP protocol version tracked by this SDK.
const ProtocolVersion = 1

// Agent methods (called by Client on Agent).
const (
	MethodInitialize             = "initialize"
	MethodAuthenticate           = "authenticate"
	MethodProvidersList          = "providers/list"
	MethodProvidersSet           = "providers/set"
	MethodProvidersDisable       = "providers/disable"
	MethodSessionNew             = "session/new"
	MethodSessionLoad            = "session/load"
	MethodSessionSetMode         = "session/set_mode"
	MethodSessionSetConfigOption = "session/set_config_option"
	MethodSessionPrompt          = "session/prompt"
	MethodSessionCancel          = "session/cancel"
	MethodSessionList            = "session/list"
	MethodSessionDelete          = "session/delete"
	MethodSessionFork            = "session/fork"
	MethodSessionResume          = "session/resume"
	MethodSessionClose           = "session/close"
	MethodLogout                 = "logout"
	MethodNesStart               = "nes/start"
	MethodNesSuggest             = "nes/suggest"
	MethodNesAccept              = "nes/accept"
	MethodNesReject              = "nes/reject"
	MethodNesClose               = "nes/close"
	MethodDocumentDidOpen        = "document/didOpen"
	MethodDocumentDidChange      = "document/didChange"
	MethodDocumentDidClose       = "document/didClose"
	MethodDocumentDidSave        = "document/didSave"
	MethodDocumentDidFocus       = "document/didFocus"
)

// Client methods (called by Agent on Client).
const (
	MethodSessionRequestPermission = "session/request_permission"
	MethodSessionUpdate            = "session/update"
	MethodFsWriteTextFile          = "fs/write_text_file"
	MethodFsReadTextFile           = "fs/read_text_file"
	MethodTerminalCreate           = "terminal/create"
	MethodTerminalOutput           = "terminal/output"
	MethodTerminalRelease          = "terminal/release"
	MethodTerminalWaitForExit      = "terminal/wait_for_exit"
	MethodTerminalKill             = "terminal/kill"
	MethodMcpConnect               = "mcp/connect"
	MethodMcpMessage               = "mcp/message"
	MethodMcpDisconnect            = "mcp/disconnect"
	MethodElicitationCreate        = "elicitation/create"
	MethodElicitationComplete      = "elicitation/complete"
)

// Protocol methods.
const (
	MethodCancelRequest = "$/cancel_request"
)
