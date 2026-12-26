// OSIRIS JSON SDK - diagnostic codes emitted by the validation engine.
//
// Each constant names one OSIRIS JSON V-* code from the embedded
// diagnostic registry, which owns its meaning, stage, severity, title
// and OSIRIS JSON Specification reference. The engine refers to codes
// only through these constants, and [New] checks that every code listed
// in level1Codes, level2Codes and level3Codes is registered, current
// and assigned to the level that emits it.

package validation

// Document codes.
const (
	codeDocNotObject        = "V-DOC-001"
	codeDocMissingField     = "V-DOC-002"
	codeDocVersionFormat    = "V-DOC-003"
	codeDocUnsupportedMajor = "V-DOC-004"
	codeDocNewerMinor       = "V-DOC-005"
	codeDocSchemaValue      = "V-DOC-006"
)

// Metadata and topology codes.
const (
	codeMetaInvalid         = "V-META-001"
	codeMetaTimestamp       = "V-META-002"
	codeTopologyMissing     = "V-TPGY-001"
	codeResourcesNotArray   = "V-TPGY-002"
	codeConnectionsNotArray = "V-TPGY-003"
	codeGroupsNotArray      = "V-TPGY-004"
)

// Resource, provider, connection, group and type codes.
const (
	codeResourceFields      = "V-RES-001"
	codeResourceTypeEmpty   = "V-RES-004"
	codeResourceProvider    = "V-RES-007"
	codeConnectionFields    = "V-CONN-001"
	codeConnectionTypeEmpty = "V-CONN-006"
	codeGroupFields         = "V-GRP-001"
	codeGroupTypeEmpty      = "V-GRP-004"
	codeGroupMembers        = "V-GRP-006"
	codeGroupChildren       = "V-GRP-008"
	codeProviderMissingName = "V-PROV-001"
	codeProviderEmptyName   = "V-PROV-002"
	codeProviderNameFormat  = "V-PROV-003"
	codeTypePattern         = "V-TYPE-006"
	codeCustomType          = "V-TYPE-007"
)

// Extension codes.
const (
	codeExtensionPrefix = "V-EXT-001"
	codeExtensionFormat = "V-EXT-002"
)

// Level 2 identity and reference codes.
const (
	codeDuplicateResource   = "V-ID-001"
	codeDuplicateConnection = "V-ID-002"
	codeDuplicateGroup      = "V-ID-003"
	codeRefSource           = "V-REF-001"
	codeRefTarget           = "V-REF-002"
	codeRefMember           = "V-REF-003"
	codeRefChild            = "V-REF-004"
	codeGroupCycle          = "V-REF-005"
)

// Level 3 domain advice codes.
const (
	codeUnknownResourceType = "V-DOM-001"
	codePropertyProfile     = "V-DOM-004"
)

// codeOutputCapped notes that the diagnostic list was capped.
const codeOutputCapped = "V-DIAG-001"

// pointerVersion is the JSON Pointer of the top-level "version" member.
const pointerVersion = "/version"

// pointerSchema is the JSON Pointer of the top-level "$schema" member.
const pointerSchema = "/$schema"
