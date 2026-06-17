package worker

import "testing"

func TestProviderActivityTaskQueuesDefaultsToMock(t *testing.T) {
	got := ProviderActivityTaskQueues(nil)

	if len(got) != 1 || got[0] != "mock" {
		t.Fatalf("expected default mock queue, got %#v", got)
	}
}

func TestProviderActivityTaskQueuesNormalizesProviderPrefixes(t *testing.T) {
	got := ProviderActivityTaskQueues([]string{" mock ", "linkedin-page", "X", "main", "x", ""})
	expected := []string{"mock", "linkedin", "x"}

	if len(got) != len(expected) {
		t.Fatalf("expected queues %#v, got %#v", expected, got)
	}
	for index := range expected {
		if got[index] != expected[index] {
			t.Fatalf("expected queues %#v, got %#v", expected, got)
		}
	}
}
