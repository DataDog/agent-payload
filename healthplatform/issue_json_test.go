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

func TestIssueJSONMetadataCases(t *testing.T) {
	fixtures := map[protoreflect.Name]string{
		"data_loss":           `{"telemetry_type":1,"unit":1,"measure":2,"amount":42.5,"window_seconds":86400,"sources":[{"name":"access","service":"web"}]}`,
		"autodiscovery_error": `{"entity_name":"pod","error_message":"invalid","error_source":"annotation"}`,
		"socket_access":       `{"paths":["/one","/two"],"os":"linux","integration":"docker","error":"denied"}`,
		"invalid_config":      `{"config_path":"agent.yaml","violations":[{"path":"enabled","message":"invalid","actual_type":"string","expected_types":["bool"],"default_status":"available","default_value":false,"reverted":true}]}`,
		"attributes":          `{"custom":42}`,
	}
	extra, err := structpb.NewStruct(map[string]any{"impact": "affected", "custom": 42})
	if err != nil {
		t.Fatal(err)
	}
	fields := (&Issue{}).ProtoReflect().Descriptor().Oneofs().ByName("metadata").Fields()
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
			want := `{"extra":{"custom":42,"impact":"affected"},"impact":"affected","` + string(field.Name()) + `":` + fixture + `}`
			checkIssueJSON(t, issue, want)
		})
	}
}

func TestIssueJSONDataLossCauses(t *testing.T) {
	fixtures := map[protoreflect.Name]string{
		"log_rotation": `{"recent_bytes":42,"recent_rotations":3,"source_count":2,"source_service_pairs_omitted":1,` +
			`"last_loss_at":"2026-01-02T03:04:05Z","sources":[{"source":"access","service":"web","bytes":32,"rotations":2}]}`,
		"dogstatsd_client_drops": `{"client_library":"go","client_transport":"udp","agent_hostname":"node","dropped_ratio":0.1,` +
			`"dropped_ratio_threshold":0.05,"bytes_sent":378,"bytes_dropped":42,"bytes_dropped_queue":0,"bytes_dropped_writer":0,` +
			`"bytes_dropped_unclassified":42,"drop_reason_breakdown_complete":true}`,
	}
	extra, err := structpb.NewStruct(map[string]any{"lost": 42})
	if err != nil {
		t.Fatal(err)
	}
	fields := (&DataLoss{}).ProtoReflect().Descriptor().Oneofs().ByName("cause").Fields()
	for index := 0; index < fields.Len(); index++ {
		field := fields.Get(index)
		t.Run(string(field.Name()), func(t *testing.T) {
			fixture, ok := fixtures[field.Name()]
			if !ok {
				t.Fatalf("missing fixture for %s", field.Name())
			}
			loss := &DataLoss{Unit: LossUnit_LOSS_UNIT_BYTES, Amount: 42}
			cause := loss.ProtoReflect().Mutable(field).Message().Interface()
			if err := json.Unmarshal([]byte(fixture), cause); err != nil {
				t.Fatal(err)
			}
			issue := &Issue{Extra: extra, Metadata: &Issue_DataLoss{DataLoss: loss}}
			want := `{"extra":{"lost":42},"data_loss":{"unit":1,"amount":42,"` + string(field.Name()) + `":` + fixture + `}}`
			checkIssueJSON(t, issue, want)
			checkIssueProto(t, issue)
		})
	}
}

func TestIssueJSONDropReasonPresence(t *testing.T) {
	drops := &DogstatsdClientDrops{BytesDroppedQueue: proto.Float64(0)}
	loss := &DataLoss{Cause: &DataLoss_DogstatsdClientDrops{DogstatsdClientDrops: drops}}
	issue := &Issue{Metadata: &Issue_DataLoss{DataLoss: loss}}
	checkIssueJSON(t, issue, `{"data_loss":{"dogstatsd_client_drops":{"bytes_dropped_queue":0}}}`)
	drops.BytesDroppedQueue = nil
	drops.BytesDroppedWriter = proto.Float64(0)
	checkIssueJSON(t, issue, `{"data_loss":{"dogstatsd_client_drops":{"bytes_dropped_writer":0}}}`)
}

func TestIssueJSONDataLossReuse(t *testing.T) {
	rotation := &LogRotationLoss{RecentBytes: 42}
	loss := &DataLoss{Amount: 42, Cause: &DataLoss_LogRotation{LogRotation: rotation}}
	issue := &Issue{Metadata: &Issue_DataLoss{DataLoss: loss}}
	if err := json.Unmarshal([]byte(`{"data_loss":{"log_rotation":{"recent_rotations":3}}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.GetDataLoss() != loss || loss.GetLogRotation() != rotation || rotation.RecentBytes != 42 || rotation.RecentRotations != 3 {
		t.Fatalf("partial update did not merge: %v", issue)
	}
	if err := json.Unmarshal([]byte(`{"data_loss":{"dogstatsd_client_drops":{}}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.GetDataLoss().GetDogstatsdClientDrops() == nil {
		t.Fatalf("expected client drops to replace log rotation: %v", issue)
	}
	if err := json.Unmarshal([]byte(`{"data_loss":{"dogstatsd_client_drops":null}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.GetDataLoss() != loss || loss.Cause != nil || loss.Amount != 42 {
		t.Fatalf("expected only the cause to be cleared: %v", issue)
	}
}

func checkIssueJSON(t *testing.T, issue *Issue, want string) {
	t.Helper()
	data, err := json.Marshal(issue)
	if err != nil {
		t.Fatal(err)
	}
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
	var fromAgent Issue
	if err := protojson.Unmarshal(data, &fromAgent); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(issue, &fromAgent) {
		t.Fatalf("protojson decoded %s as %v, want %v", data, &fromAgent, issue)
	}
}

func TestIssueExtraAndMetadataProto(t *testing.T) {
	extra, err := structpb.NewStruct(map[string]any{"error": "denied", "impact": "affected"})
	if err != nil {
		t.Fatal(err)
	}
	issue := &Issue{Extra: extra, Impact: "affected", Metadata: &Issue_SocketAccess{SocketAccess: &SocketAccess{Error: "denied"}}}
	checkIssueProto(t, issue)
}

func checkIssueProto(t *testing.T, issue *Issue) {
	t.Helper()
	for _, codec := range []struct {
		name      string
		marshal   func(proto.Message) ([]byte, error)
		unmarshal func([]byte, proto.Message) error
	}{
		{"protojson", protojson.Marshal, protojson.Unmarshal},
		{"protojson_proto_names", protojson.MarshalOptions{UseProtoNames: true}.Marshal, protojson.Unmarshal},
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
		`{"attributes":{},"invalid_config":{},"socket_access":{"error":"denied"}}`,
		`{"socket_access":{"error":"denied"},"invalid_config":{},"attributes":{}}`,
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
	issue = &Issue{Id: "original", Metadata: &Issue_SocketAccess{SocketAccess: socket}}
	for _, input := range []string{`null`, `{"unknown":true,"Metadata":{"future":{}}}`, `{"title":"updated","attributes":null}`} {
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
	if err := json.Unmarshal([]byte(`{"attributes":{"custom":42}}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.GetAttributes() == nil || issue.Extra == nil {
		t.Fatalf("expected attributes to replace socket_access only: %v", issue)
	}
	if err := json.Unmarshal([]byte(`{"attributes":null}`), issue); err != nil {
		t.Fatal(err)
	}
	if issue.Metadata != nil || issue.Extra == nil || issue.Id != "original" {
		t.Fatalf("expected only attributes to be cleared: %v", issue)
	}
}
