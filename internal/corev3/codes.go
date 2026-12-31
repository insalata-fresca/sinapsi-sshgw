package corev3

const (
	Understood         = 0x00
	UnknownVerb        = 0x01
	VerbDirectory      = 0x02
	UnknownSubcommand  = 0x03
	MissingSubcommand  = 0x04
	UnknownOption      = 0x05
	UnexpectedValue    = 0x06
	MissingValue       = 0x07
	ValueForm          = 0x08
	OptionLikeValue    = 0x09
	RepeatedOption     = 0x0A
	DashdashRefused    = 0x0B
	OptionAfterOperand = 0x0C
	BadArgument        = 0x0D
	TooFewOperands     = 0x0E
	TooManyOperands    = 0x0F
	ForbiddenEffect    = 0x11
	SelectorMissing    = 0x12
	SendsAfterPipe     = 0x13
	FollowsLinks       = 0x14
	NoTarget           = 0x15
	NeedsOption        = 0x16
	ValuesDiffer       = 0x17 // protocol 4
	ExcludedOption     = 0x18 // protocol 4
	InvalidUTF8        = 0x20
	Blank              = 0x21
	ControlCharacter   = 0x22
	SplitError         = 0x23
	NoStage            = 0x24
	TooManyWords       = 0x25
	TooMuchText        = 0x26
	NetLimit           = 0x30
	NetRefused         = 0x31
	BadDirectory       = 0x40
	DirectoryRefused   = 0x41
	ServerWord         = 0x42
	PathRelative       = 0x43
	PathRefused        = 0x44
	WalkRefused        = 0x45
	WriteRefused       = 0x46
	WriteNotListed     = 0x47
	WriteInDirectory   = 0x48
	UploadRefused      = 0x49
	ParentRefused      = 0x4A
	SeveralWrites      = 0x4B
	RunsUnasked        = 0x4C
	SendsBeforeWrite   = 0x4D
)

func CodeName(code byte) string {
	return [...]string{
		0x00: "UNDERSTOOD",
		0x01: "UNKNOWN_VERB",
		0x02: "VERB_DIRECTORY",
		0x03: "UNKNOWN_SUBCOMMAND",
		0x04: "MISSING_SUBCOMMAND",
		0x05: "UNKNOWN_OPTION",
		0x06: "UNEXPECTED_VALUE",
		0x07: "MISSING_VALUE",
		0x08: "VALUE_FORM",
		0x09: "OPTION_LIKE_VALUE",
		0x0A: "REPEATED_OPTION",
		0x0B: "DASHDASH_REFUSED",
		0x0C: "OPTION_AFTER_OPERAND",
		0x0D: "BAD_ARGUMENT",
		0x0E: "TOO_FEW_OPERANDS",
		0x0F: "TOO_MANY_OPERANDS",
		0x11: "FORBIDDEN_EFFECT",
		0x12: "SELECTOR_MISSING",
		0x13: "SENDS_AFTER_PIPE",
		0x14: "FOLLOWS_LINKS",
		0x15: "NO_TARGET",
		0x16: "NEEDS_OPTION",
		0x17: "VALUES_DIFFER",
		0x18: "EXCLUDED_OPTION",
		0x20: "INVALID_UTF8",
		0x21: "BLANK",
		0x22: "CONTROL_CHARACTER",
		0x23: "SPLIT_ERROR",
		0x24: "NO_STAGE",
		0x25: "TOO_MANY_WORDS",
		0x26: "TOO_MUCH_TEXT",
		0x30: "NET_LIMIT",
		0x31: "NET_REFUSED",
		0x40: "BAD_DIRECTORY",
		0x41: "DIRECTORY_REFUSED",
		0x42: "SERVER_WORD",
		0x43: "PATH_RELATIVE",
		0x44: "PATH_REFUSED",
		0x45: "WALK_REFUSED",
		0x46: "WRITE_REFUSED",
		0x47: "WRITE_NOT_LISTED",
		0x48: "WRITE_IN_DIRECTORY",
		0x49: "UPLOAD_REFUSED",
		0x4A: "PARENT_REFUSED",
		0x4B: "SEVERAL_WRITES",
		0x4C: "RUNS_UNASKED",
		0x4D: "SENDS_BEFORE_WRITE",
		255:  ""}[code]
}
