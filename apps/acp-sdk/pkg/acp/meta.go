package acp

// ProtocolVersion is the ACP protocol version supported by this SDK.
const ProtocolVersion = 1

// Agent JSON-RPC method names.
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
	MethodMcpMessage             = "mcp/message"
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

// Client JSON-RPC method names.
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
	MethodMcpDisconnect            = "mcp/disconnect"
	MethodElicitationCreate        = "elicitation/create"
	MethodElicitationComplete      = "elicitation/complete"
)
