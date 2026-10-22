package schema

// ProtocolVersion is the ACP protocol version tracked by this SDK.
const ProtocolVersion = 2

// Agent methods (called by Client on Agent) in ACP v2.
const (
	MethodInitialize             = "initialize"
	MethodAuthLogin              = "auth/login"
	MethodAuthLogout             = "auth/logout"
	MethodProvidersList          = "providers/list"
	MethodProvidersSet           = "providers/set"
	MethodProvidersDisable       = "providers/disable"
	MethodSessionNew             = "session/new"
	MethodSessionSetConfigOption = "session/set_config_option"
	MethodSessionPrompt          = "session/prompt"
	MethodSessionCancel          = "session/cancel"
	MethodMcpMessage             = "mcp/message"
	MethodSessionList            = "session/list"
	MethodSessionDelete          = "session/delete"
	MethodSessionFork            = "session/fork"
	MethodSessionResume          = "session/resume"
	MethodSessionClose           = "session/close"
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

// Client methods (called by Agent on Client) in ACP v2.
const (
	MethodSessionRequestPermission = "session/request_permission"
	MethodSessionUpdate            = "session/update"
	MethodMcpConnect               = "mcp/connect"
	MethodMcpDisconnect            = "mcp/disconnect"
	MethodElicitationCreate        = "elicitation/create"
	MethodElicitationComplete      = "elicitation/complete"
)

// Protocol methods.
const (
	MethodCancelRequest = "$/cancel_request"
)

// Deprecated v1 method names kept for transitional compatibility.
const (
	MethodAuthenticate        = "authenticate"
	MethodLogout              = "logout"
	MethodSessionLoad         = "session/load"
	MethodSessionSetMode      = "session/set_mode"
	MethodFsWriteTextFile     = "fs/write_text_file"
	MethodFsReadTextFile      = "fs/read_text_file"
	MethodTerminalCreate      = "terminal/create"
	MethodTerminalOutput      = "terminal/output"
	MethodTerminalRelease     = "terminal/release"
	MethodTerminalWaitForExit = "terminal/wait_for_exit"
	MethodTerminalKill        = "terminal/kill"
)
