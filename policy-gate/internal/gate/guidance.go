package gate

// Reviewed vocabulary for the pinned public packs. A private extension's
// free text is never copied into an MCP response, even when it looks benign.
var explanations = map[string]string{
	"aws.s3.block-public-policy": "Checks the planned bucket policy block. Live exposure is outside this check.",
	"common.name":                "Checks a configured name prefix.",
	"common.ownership":           "Checks required nonblank ownership fields.",
	"common.input":               "Checks a planned scalar against the configured type and constraints.",
	"common.module":              "Checks declared module origins and optional pins. Does not resolve code.",
	"iam.wildcard":               "Reviews broad action wildcards.",
	"iam.resource":               "Checks resource wildcards for actions configured as scopable.",
	"iam.pass-role":              "Reviews PassRole against wildcard resources.",
	"iam.negative":               "Reviews exclusions in Allow statements.",
	"iam.restricted":             "Checks organization-restricted action patterns.",
	"iam.trust":                  "Reviews wildcard trust principals and supported condition shapes.",
}

func safeHint(rule, text string) string {
	for _, v := range hints[rule] {
		if v == text {
			return v
		}
	}
	return ""
}

var hints = map[string][]string{
	"aws.s3.block-public-policy": {"Enable block_public_policy on the bucket public access block and review the regenerated plan."},
	"common.name":                {"Use the configured prefix on the selected name and review any planned replacement."},
	"common.ownership":           {"Supply each missing or empty ownership tag on the configured resource."},
	"common.input":               {"Set the planned attribute to an approved value of the configured type.", "Use an approved lowercase environment name."},
	"common.module":              {"Select an approved module source and declared constraint or Git ref from the pinned configuration."},
	"iam.wildcard":               {"Replace the wildcard with the specific service operations needed by the workload."},
	"iam.resource":               {"Split out actions that require a wildcard and scope the matching action to its supported resource ARNs."},
	"iam.pass-role":              {"Limit PassRole to approved role ARNs and review the destination service constraint."},
	"iam.negative":               {"Enumerate the intended actions and resources explicitly and review exceptions separately."},
	"iam.restricted":             {"Remove the organization-restricted action or obtain a reviewed exception in the policy pack.", "Remove the organization-restricted operation or review an exception."},
	"iam.trust":                  {"Name the trusted principals explicitly or constrain them to the intended organization or principal ARN."},
}
var safeReasons = map[string]bool{
	"The plan does not establish the bucket-level block_public_policy setting.":                            true,
	"Bucket-level block_public_policy is false in the plan; this does not establish live public exposure.": true,
	"The planned attribute is missing, unknown or sensitive.":                                              true,
	"The planned name does not use the required prefix.":                                                   true,
	"Required tag owner is missing or empty.":                                                              true,
	"Required tag environment is missing or empty.":                                                        true,
	"The planned input violates the configured type, allowlist or pattern.":                                true,
	"Module source, child configuration or required revision evidence is unavailable or unsupported.":      true,
	"The declared module origin is outside the approved list.":                                             true,
	"The declared version constraint or Git ref is outside the approved list.":                             true,
	"Allow includes every action.":                                                                         true,
	"Allow includes all operations for a selected service.":                                                true,
	"Allow uses Resource * for a configured resource-scopable action.":                                     true,
	"Allow covers iam:PassRole with a wildcard resource.":                                                  true,
	"Allow uses NotAction or NotResource and needs an explicit scope review.":                              true,
	"Allow matches an organization-restricted action pattern.":                                             true,
	"Wildcard trust principal has no condition.":                                                           true,
	"Wildcard trust principal has only a wildcard principal ARN test.":                                     true,
	"The effect of the trust conditions on the wildcard principal is unclassified.":                        true,
	"A rendered document or supported statement is unavailable, masked or malformed.":                      true,
}
