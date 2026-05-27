package codeagent

import "encoding/json"

func bundleToMap(bundle ContextBundle) map[string]interface{} {
	return map[string]interface{}{
		"instruction":     bundle.Instruction,
		"repo_source":     bundle.RepoSource,
		"workspace":       bundle.Workspace,
		"repo_dir":        bundle.RepoDir,
		"changed_files":   bundle.ChangedFiles,
		"diff_stat":       bundle.DiffStat,
		"diff":            bundle.Diff,
		"test_command":    bundle.TestCommand,
		"test_status":     bundle.TestStatus,
		"test_output":     bundle.TestOutput,
		"review_required": bundle.ReviewRequired,
	}
}

func mapToBundle(values map[string]interface{}) ContextBundle {
	bundle := ContextBundle{
		Instruction:    stringValue(values["instruction"]),
		RepoSource:     stringValue(values["repo_source"]),
		Workspace:      stringValue(values["workspace"]),
		RepoDir:        stringValue(values["repo_dir"]),
		DiffStat:       stringValue(values["diff_stat"]),
		Diff:           stringValue(values["diff"]),
		TestCommand:    stringValue(values["test_command"]),
		TestStatus:     stringValue(values["test_status"]),
		TestOutput:     stringValue(values["test_output"]),
		ReviewRequired: boolValue(values["review_required"]),
	}
	if items, ok := values["changed_files"].([]string); ok {
		bundle.ChangedFiles = items
		return bundle
	}
	if raw, ok := values["changed_files"].([]interface{}); ok {
		for _, item := range raw {
			bundle.ChangedFiles = append(bundle.ChangedFiles, stringValue(item))
		}
	}
	return bundle
}

func stringValue(value interface{}) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return ""
}

func boolValue(value interface{}) bool {
	if value == nil {
		return false
	}
	if flag, ok := value.(bool); ok {
		return flag
	}
	return false
}

func summaryJSON(result Result) (string, error) {
	data, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

