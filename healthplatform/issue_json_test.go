package healthplatform

import (
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestIssueJSONCompatibility(t *testing.T) {
	extra, err := structpb.NewStruct(map[string]any{"lost": 42})
	if err != nil {
		t.Fatal(err)
	}
	report := &HealthReport{Issues: map[string]*Issue{
		"check": {
			Id:             "example",
			Title:          "bad UTF-8: \xff",
			Severity:       IssueSeverity_ISSUE_SEVERITY_HIGH,
			Extra:          extra,
			Remediation:    &Remediation{Summary: "fix", Steps: []*RemediationStep{{Order: 1, Text: "restart"}}},
			PersistedIssue: &PersistedIssue{State: IssueState_ISSUE_STATE_ACTIVE},
			IssueType:      "example_issue",
		},
		"empty": {},
	}}
	const want = `{"issues":{"check":{"id":"example","title":"bad UTF-8: \ufffd","severity":3,"extra":{"lost":42},` +
		`"remediation":{"summary":"fix","steps":[{"order":1,"text":"restart"}]},"persisted_issue":{"state":4},"issue_type":"example_issue"},"empty":{}}}`
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("got %s, want %s", data, want)
	}
}

func TestIssueJSONDetailsCases(t *testing.T) {
	fixtures := map[protoreflect.Name]string{
		"autodiscovery_error": `{"entity_name":"pod","error_message":"invalid","error_source":"annotation"}`,
		"socket_access":       `{"paths":["/one","/two"],"os":"linux","integration":"docker","error":"denied"}`,
		"invalid_config":      `{"config_path":"agent.yaml","violations":[{"path":"enabled","message":"invalid","actual_type":"string","expected_types":["bool"],"default_status":"available","default_value":false,"reverted":true}]}`,
		"untyped_details":     `{"custom":42}`,
	}
	extra, err := structpb.NewStruct(map[string]any{"impact": "affected", "custom": 42})
	if err != nil {
		t.Fatal(err)
	}
	fields := (&Issue{}).ProtoReflect().Descriptor().Oneofs().ByName("details").Fields()
	for index := 0; index < fields.Len(); index++ {
		field := fields.Get(index)
		t.Run(string(field.Name()), func(t *testing.T) {
			fixture, ok := fixtures[field.Name()]
			if !ok {
				t.Fatalf("missing fixture for %s", field.Name())
			}
			issue := &Issue{Extra: extra, Impact: "affected"}
			detail := issue.ProtoReflect().Mutable(field).Message().Interface()
			if err := json.Unmarshal([]byte(fixture), detail); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(issue)
			if err != nil {
				t.Fatal(err)
			}
			want := `{"extra":{"custom":42,"impact":"affected"},"impact":"affected","` + string(field.Name()) + `":` + fixture + `}`
			if string(data) != want {
				t.Fatalf("got %s, want %s", data, want)
			}
			var decoded Issue
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(issue, &decoded) {
				t.Fatalf("round trip of %s got %v, want %v", data, &decoded, issue)
			}
		})
	}
}

func TestIssueExtraAndDetailsProto(t *testing.T) {
	extra, err := structpb.NewStruct(map[string]any{"error": "denied", "impact": "affected"})
	if err != nil {
		t.Fatal(err)
	}
	issue := &Issue{Extra: extra, Impact: "affected", Details: &Issue_SocketAccess{SocketAccess: &SocketAccess{Error: "denied"}}}
	for _, codec := range []struct {
		name      string
		marshal   func(proto.Message) ([]byte, error)
		unmarshal func([]byte, proto.Message) error
	}{
		{"protojson", protojson.Marshal, protojson.Unmarshal},
		{"binary", proto.Marshal, proto.Unmarshal},
	} {
		t.Run(codec.name, func(t *testing.T) {
			data, err := codec.marshal(issue)
			if err != nil {
				t.Fatal(err)
			}
			var decoded Issue
			if err := codec.unmarshal(data, &decoded); err != nil {
				t.Fatal(err)
			}
			if !proto.Equal(issue, &decoded) {
				t.Fatalf("got %v, want %v", &decoded, issue)
			}
		})
	}
}

func TestIssueJSONMultipleCases(t *testing.T) {
	for _, input := range []string{
		`{"untyped_details":{},"invalid_config":{},"socket_access":{"error":"denied"}}`,
		`{"socket_access":{"error":"denied"},"invalid_config":{},"untyped_details":{}}`,
	} {
		var issue Issue
		if err := json.Unmarshal([]byte(input), &issue); err != nil {
			t.Fatal(err)
		}
		if issue.GetSocketAccess().GetError() != "denied" {
			t.Fatalf("expected socket_access for %s, got %v", input, &issue)
		}
	}
}

func TestIssueJSONReuse(t *testing.T) {
	var issue *Issue
	if data, err := issue.MarshalJSON(); err != nil || string(data) != "null" {
		t.Fatalf("nil Issue: got %s, %v", data, err)
	}
	socket := &SocketAccess{Paths: []string{"/one"}, Error: "unavailable"}
	issue = &Issue{Id: "original", Details: &Issue_SocketAccess{SocketAccess: socket}}
	for _, input := range []string{`null`, `{"unknown":true,"Details":{"future":{}}}`, `{"title":"updated","untyped_details":null}`} {
		if err := json.Unmarshal([]byte(input), issue); err != nil {
			t.Fatal(err)
		}
		if issue.Id != "original" || issue.GetSocketAccess() != socket {
			t.Fatalf("%s changed omitted fields: %v", input, issue)
		}
	}
	if err := json.Unmarshal([]byte(`{"socket_access":{"error":"denied","unknown":true}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.Title != "updated" || issue.GetSocketAccess() != socket || socket.Error != "denied" || len(socket.Paths) != 1 {
		t.Fatalf("partial update did not merge: %v", issue)
	}
	if err := json.Unmarshal([]byte(`{"extra":{"custom":42}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.Extra == nil || issue.GetSocketAccess() != socket {
		t.Fatalf("extra should coexist with socket_access: %v", issue)
	}
	if err := json.Unmarshal([]byte(`{"untyped_details":{"custom":42}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.GetUntypedDetails() == nil || issue.Extra == nil {
		t.Fatalf("expected untyped_details to replace socket_access only: %v", issue)
	}
	if err := json.Unmarshal([]byte(`{"untyped_details":null}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.Details != nil || issue.Extra == nil || issue.Id != "original" {
		t.Fatalf("expected only untyped_details to be cleared: %v", issue)
	}
}
