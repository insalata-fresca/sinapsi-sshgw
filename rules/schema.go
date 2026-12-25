package rules

// File names the required sections of the embedded rules.
type File struct {
	Format                    string                      `json:"format"`
	Version                   int                         `json:"version"`
	ProtectedPaths            []Row                       `json:"protectedPaths"`
	GlobalDeny                []Row                       `json:"globalDeny"`
	GlobalAllowOverride       []Row                       `json:"globalAllowOverride"`
	SafeDevPaths              []Row                       `json:"safeDevPaths"`
	AptCacheGrammar           Grammar                     `json:"aptCacheGrammar"`
	AptCacheReads             []Row                       `json:"aptCacheReads"`
	AutoApprovedCommands      []Row                       `json:"autoApprovedCommands"`
	ClientValues              map[string][]Row            `json:"clientValues"`
	CredentialPackages        []Row                       `json:"credentialPackages"`
	CurlFileFlags             []Row                       `json:"curlFileFlags"`
	CurlGrammar               Grammar                     `json:"curlGrammar"`
	CurlUnsafeOptions         []Row                       `json:"curlUnsafeOptions"`
	DateGrammar               Grammar                     `json:"dateGrammar"`
	DateValueOptions          []Row                       `json:"dateValueOptions"`
	DockerComposeConfigUnsafe []Row                       `json:"dockerComposeConfigUnsafe"`
	EngineLong                []Row                       `json:"engineLong"`
	FfprobeSwitches           []Row                       `json:"ffprobeSwitches"`
	FfprobeValues             []Row                       `json:"ffprobeValues"`
	FileUnsafeOptions         []Row                       `json:"fileUnsafeOptions"`
	GetentDatabases           []Row                       `json:"getentDatabases"`
	GetentGrammar             Grammar                     `json:"getentGrammar"`
	GitBranchListFlags        []Row                       `json:"gitBranchListFlags"`
	GitBranchUnsafe           []Row                       `json:"gitBranchUnsafe"`
	GitConfigReadModes        []Row                       `json:"gitConfigReadModes"`
	GitConfigReadOptions      []Row                       `json:"gitConfigReadOptions"`
	GitCountObjectsGrammar    Grammar                     `json:"gitCountObjectsGrammar"`
	GitDiffSummary            []Row                       `json:"gitDiffSummary"`
	GitForEachRefGrammar      Grammar                     `json:"gitForEachRefGrammar"`
	GitPatchFlags             []Row                       `json:"gitPatchFlags"`
	GitReflogReadSubcommands  []Row                       `json:"gitReflogReadSubcommands"`
	GitRemoteReadSubcommands  []Row                       `json:"gitRemoteReadSubcommands"`
	GitRevParseGrammar        Grammar                     `json:"gitRevParseGrammar"`
	GitSymbolicRefGrammar     Grammar                     `json:"gitSymbolicRefGrammar"`
	GitTagListFlags           []Row                       `json:"gitTagListFlags"`
	GitTagUnsafe              []Row                       `json:"gitTagUnsafe"`
	GitUnsafeOptions          []Row                       `json:"gitUnsafeOptions"`
	GlobalReadOptions         map[string]Options          `json:"globalReadOptions"`
	GrepGrammar               Grammar                     `json:"grepGrammar"`
	GrepValueLongOptions      []Row                       `json:"grepValueLongOptions"`
	HeadscaleGrammar          Grammar                     `json:"headscaleGrammar"`
	HostnameReadOptions       []Row                       `json:"hostnameReadOptions"`
	HostnamectlGrammar        Grammar                     `json:"hostnamectlGrammar"`
	JournalFields             []Row                       `json:"journalFields"`
	JournalLineModes          []Row                       `json:"journalLineModes"`
	JournalctlGrammar         Grammar                     `json:"journalctlGrammar"`
	LocateGrammar             Grammar                     `json:"locateGrammar"`
	LogreadGrammar            Grammar                     `json:"logreadGrammar"`
	LsValueLongOptions        []Row                       `json:"lsValueLongOptions"`
	MutatingVerbs             []Row                       `json:"mutatingVerbs"`
	NatsGrammar               Grammar                     `json:"natsGrammar"`
	NatsServerChecks          []Row                       `json:"natsServerChecks"`
	NatsSubUnsafe             []Row                       `json:"natsSubUnsafe"`
	NatsUnsafe                []Row                       `json:"natsUnsafe"`
	NestedReads               map[string]map[string][]Row `json:"nestedReads"`
	NetcatUnsafeOptions       []Row                       `json:"netcatUnsafeOptions"`
	NetworkClients            []Row                       `json:"networkClients"`
	OpkgGrammar               Grammar                     `json:"opkgGrammar"`
	OutputFormatOptions       map[string][]Row            `json:"outputFormatOptions"`
	PsValued                  []Row                       `json:"psValued"`
	ReadVerbs                 map[string]Verb             `json:"readVerbs"`
	RecordMetadata            []Row                       `json:"recordMetadata"`
	RefusedOptions            map[string]Refusal          `json:"refusedOptions"`
	RefusesPipedInput         []Row                       `json:"refusesPipedInput"`
	ReversibleSubcommands     map[string][]Row            `json:"reversibleSubcommands"`
	ReversibleVerbs           []Row                       `json:"reversibleVerbs"`
	RgGrammar                 Grammar                     `json:"rgGrammar"`
	RgUnsafeOptions           []Row                       `json:"rgUnsafeOptions"`
	RgValueLongOptions        []Row                       `json:"rgValueLongOptions"`
	SensitiveKeys             []Row                       `json:"sensitiveKeys"`
	SensorsGrammar            Grammar                     `json:"sensorsGrammar"`
	SkopeoGrammar             Grammar                     `json:"skopeoGrammar"`
	SystemBins                []Row                       `json:"systemBins"`
	SystemctlGrammar          Grammar                     `json:"systemctlGrammar"`
	SystemdAnalyzeGrammar     Grammar                     `json:"systemdAnalyzeGrammar"`
	SystemdAnalyzeReads       []Row                       `json:"systemdAnalyzeReads"`
	SystemdAnalyzeUnsafe      []Row                       `json:"systemdAnalyzeUnsafe"`
	TailscaleFlags            map[string][]Row            `json:"tailscaleFlags"`
	TreeValueOptions          []Row                       `json:"treeValueOptions"`
	UniqOptions               Options                     `json:"uniqOptions"`
	WgShowUnsafe              []Row                       `json:"wgShowUnsafe"`
	WgetReadSwitches          []Row                       `json:"wgetReadSwitches"`
	WgetReadValues            []Row                       `json:"wgetReadValues"`
	XxdOptions                Options                     `json:"xxdOptions"`
	ZstdcatGrammar            Grammar                     `json:"zstdcatGrammar"`
	GeneratedPackages         []Row                       `json:"generatedPackages"`
	NetworkSchemes            []Row                       `json:"networkSchemes"`
	WriteRoots                []Row                       `json:"writeRoots"`
	ShallowWriteRoots         []Row                       `json:"shallowWriteRoots"`
	ProtectedUnitPrefixes     []Row                       `json:"protectedUnitPrefixes"`
	ProtectedUnitNames        []Row                       `json:"protectedUnitNames"`
	ProtectedUnitParts        []Row                       `json:"protectedUnitParts"`
	SecretParts               []Row                       `json:"secretParts"`
	SecretEndings             []Row                       `json:"secretEndings"`
	UciSecrets                []Row                       `json:"uciSecrets"`
	UciCredentialParts        []Row                       `json:"uciCredentialParts"`
	UciCredentialEndings      []Row                       `json:"uciCredentialEndings"`
	StoreFolders              []Row                       `json:"storeFolders"`
	EngineShort               []Row                       `json:"engineShort"`
	ProtectedStateFolders     []Row                       `json:"protectedStateFolders"`
	ExecutableEndings         []Row                       `json:"executableEndings"`
	ProtectedComponents       []Row                       `json:"protectedComponents"`
	ProtectedUploadRoots      []Row                       `json:"protectedUploadRoots"`
	GitObjectFlags            []Row                       `json:"gitObjectFlags"`
	GitDeleteFlags            []Row                       `json:"gitDeleteFlags"`
	InitScripts               []Row                       `json:"initScripts"`
	PruneKinds                []Row                       `json:"pruneKinds"`
	RemoveFlags               []Row                       `json:"removeFlags"`
	ProxmoxTools              []Row                       `json:"proxmoxTools"`
	GitHistoryRefusal         Refusal                     `json:"gitHistoryRefusal"`
	GitStatusRefusal          Refusal                     `json:"gitStatusRefusal"`
	ZpoolRefusal              Refusal                     `json:"zpoolRefusal"`
}

type Row struct {
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	Origin string `json:"origin,omitempty"`
}
type Verb struct {
	Kind       string `json:"kind"`
	Read       []Row  `json:"read,omitempty"`
	Mutating   []Row  `json:"mutating,omitempty"`
	WriteFlags []Row  `json:"writeFlags,omitempty"`
	Source     string `json:"source,omitempty"`
}
type Options struct {
	Switches []Row  `json:"switches,omitempty"`
	Values   []Row  `json:"values,omitempty"`
	Source   string `json:"source,omitempty"`
}
type Grammar struct {
	Switches string `json:"switches,omitempty"`
	Values   string `json:"values,omitempty"`
	Attached string `json:"attached,omitempty"`
	Long     []Row  `json:"long,omitempty"`
	Valued   []Row  `json:"valued,omitempty"`
	Negated  bool   `json:"negated,omitempty"`
	Source   string `json:"source,omitempty"`
}
type Refusal struct {
	Short      string `json:"short,omitempty"`
	TakesValue string `json:"takesValue,omitempty"`
	Long       []Row  `json:"long,omitempty"`
	Safe       []Row  `json:"safe,omitempty"`
	Source     string `json:"source,omitempty"`
}
