package worker

import (
	"strings"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/integration"
)

func ProviderActivityTaskQueues(configured []string) []string {
	if len(configured) == 0 {
		configured = []string{integration.ProviderMock}
	}

	result := make([]string, 0, len(configured))
	seen := map[string]bool{}
	for _, queue := range configured {
		queue = strings.TrimSpace(strings.ToLower(queue))
		if queue == "" {
			continue
		}
		queue = strings.Split(queue, "-")[0]
		if queue == "" || queue == MainTaskQueue || seen[queue] {
			continue
		}
		seen[queue] = true
		result = append(result, queue)
	}
	if len(result) == 0 {
		return []string{integration.ProviderMock}
	}
	return result
}
