package core

func IsTaskTerminal(status string) bool {
	switch status {
	case TaskStatusSucceeded, TaskStatusFailed, TaskStatusCanceled, TaskStatusTimeout:
		return true
	default:
		return false
	}
}

func SecurityRank(level string) int {
	switch level {
	case "high":
		return 3
	case "medium":
		return 2
	default:
		return 1
	}
}
