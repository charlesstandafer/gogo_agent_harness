package acp

import "github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/schema"

// Agent JSON-RPC method names in ACP v2.
const (
	MethodInitialize             = schema.MethodInitialize
	MethodAuthLogin              = schema.MethodAuthLogin
	MethodAuthLogout             = schema.MethodAuthLogout
	MethodProvidersList          = schema.MethodProvidersList
	MethodProvidersSet           = schema.MethodProvidersSet
	MethodProvidersDisable       = schema.MethodProvidersDisable
	MethodSessionNew             = schema.MethodSessionNew
	MethodSessionSetConfigOption = schema.MethodSessionSetConfigOption
	MethodSessionPrompt          = schema.MethodSessionPrompt
	MethodSessionCancel          = schema.MethodSessionCancel
	MethodMcpMessage             = schema.MethodMcpMessage
	MethodSessionList            = schema.MethodSessionList
	MethodSessionDelete          = schema.MethodSessionDelete
	MethodSessionFork            = schema.MethodSessionFork
	MethodSessionResume          = schema.MethodSessionResume
	MethodSessionClose           = schema.MethodSessionClose
	MethodNesStart               = schema.MethodNesStart
	MethodNesSuggest             = schema.MethodNesSuggest
	MethodNesAccept              = schema.MethodNesAccept
	MethodNesReject              = schema.MethodNesReject
	MethodNesClose               = schema.MethodNesClose
	MethodDocumentDidOpen        = schema.MethodDocumentDidOpen
	MethodDocumentDidChange      = schema.MethodDocumentDidChange
	MethodDocumentDidClose       = schema.MethodDocumentDidClose
	MethodDocumentDidSave        = schema.MethodDocumentDidSave
	MethodDocumentDidFocus       = schema.MethodDocumentDidFocus
)

// Client JSON-RPC method names in ACP v2.
const (
	MethodSessionRequestPermission = schema.MethodSessionRequestPermission
	MethodSessionUpdate            = schema.MethodSessionUpdate
	MethodMcpConnect               = schema.MethodMcpConnect
	MethodMcpDisconnect            = schema.MethodMcpDisconnect
	MethodElicitationCreate        = schema.MethodElicitationCreate
	MethodElicitationComplete      = schema.MethodElicitationComplete
)

// Protocol JSON-RPC method names.
const (
	MethodCancelRequest = schema.MethodCancelRequest
)

// Deprecated v1 method names kept for transitional compatibility.
const (
	MethodAuthenticate        = schema.MethodAuthenticate
	MethodLogout              = schema.MethodLogout
	MethodSessionLoad         = schema.MethodSessionLoad
	MethodSessionSetMode      = schema.MethodSessionSetMode
	MethodFsWriteTextFile     = schema.MethodFsWriteTextFile
	MethodFsReadTextFile      = schema.MethodFsReadTextFile
	MethodTerminalCreate      = schema.MethodTerminalCreate
	MethodTerminalOutput      = schema.MethodTerminalOutput
	MethodTerminalRelease     = schema.MethodTerminalRelease
	MethodTerminalWaitForExit = schema.MethodTerminalWaitForExit
	MethodTerminalKill        = schema.MethodTerminalKill
)
