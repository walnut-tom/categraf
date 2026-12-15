//go:build !no_logs

package processor

import (
	"testing"

	logsconfig "flashcat.cloud/categraf/config/logs"
	"flashcat.cloud/categraf/logs/message"
)

func TestApplyKeyReplaceRules(t *testing.T) {
	rules := []*logsconfig.ProcessingRule{
		{Name: "rename-trace", Type: logsconfig.ReplaceKey, Pattern: "^traceId$", ReplacePlaceholder: "trace_id"},
		{Name: "strip-prefix", Type: logsconfig.ReplaceKey, Pattern: "^mdc_(.+)$", ReplacePlaceholder: "$1"},
	}
	if err := logsconfig.CompileProcessingRules(rules); err != nil {
		t.Fatalf("compile rules: %v", err)
	}

	source := logsconfig.NewLogSource("test", &logsconfig.LogsConfig{})
	msg := message.NewMessageWithSource([]byte("hello"), message.StatusInfo, source, 0)
	msg.ExtraFields = map[string]string{
		"traceId":     "abc",
		"mdc_user_id": "u1",
		"keep":        "yes",
	}
	msg.Origin.SetTags([]string{"mdc_env:prod", "keep:yes"})

	p := &Processor{processingRules: rules}
	p.applyKeyReplaceRules(msg)

	for key, want := range map[string]string{
		"trace_id": "abc",
		"user_id":  "u1",
		"keep":     "yes",
	} {
		if got := msg.ExtraFields[key]; got != want {
			t.Fatalf("extra field %s = %q, want %q", key, got, want)
		}
	}
	if _, exists := msg.ExtraFields["traceId"]; exists {
		t.Fatal("traceId should be renamed")
	}
	if _, exists := msg.ExtraFields["mdc_user_id"]; exists {
		t.Fatal("mdc_user_id should be renamed")
	}

	tags := msg.Origin.RuntimeTags()
	if len(tags) != 2 || tags[0] != "env:prod" || tags[1] != "keep:yes" {
		t.Fatalf("runtime tags = %v, want [env:prod keep:yes]", tags)
	}
}

func TestReplaceKeyKeepsSharedRulesIntact(t *testing.T) {
	// Multiple pipelines can share a global rule slice with spare capacity.
	global := make([]*logsconfig.ProcessingRule, 1, 2)
	global[0] = &logsconfig.ProcessingRule{Type: logsconfig.ReplaceKey, Pattern: "^prefix_", ReplacePlaceholder: ""}
	local := []*logsconfig.ProcessingRule{{Type: logsconfig.ReplaceKey, Pattern: "^field$", ReplacePlaceholder: "renamed"}}
	for _, rules := range [][]*logsconfig.ProcessingRule{global, local} {
		if err := logsconfig.CompileProcessingRules(rules); err != nil {
			t.Fatal(err)
		}
	}
	source := logsconfig.NewLogSource("app", &logsconfig.LogsConfig{ProcessingRules: local})
	msg := message.NewMessageWithSource([]byte("line"), "", source, 0)
	msg.ExtraFields = map[string]string{"prefix_field": "value"}
	p := New(nil, nil, global, nil, nil)
	p.applyKeyReplaceRules(msg)
	if msg.ExtraFields["renamed"] != "value" {
		t.Fatalf("expected global then local rename, got %v", msg.ExtraFields)
	}
	if global[:2][1] != nil {
		t.Fatal("the source rule was written into the shared global rule array")
	}
}
