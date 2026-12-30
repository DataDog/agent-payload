package healthplatform

import (
	"encoding/json"

	"google.golang.org/protobuf/types/known/structpb"
)

type issueAlias Issue

type issueJSON struct {
	*issueAlias
	// Shadow the generated oneof wrapper, which encoding/json cannot decode.
	Details json.RawMessage `json:",omitempty"`
	issueDetails
}

type issueDetails struct {
	AutodiscoveryError *AutodiscoveryError `json:"autodiscovery_error,omitempty"`
	SocketAccess       *SocketAccess       `json:"socket_access,omitempty"`
	InvalidConfig      *InvalidConfig      `json:"invalid_config,omitempty"`
	UntypedDetails     *structpb.Struct    `json:"untyped_details,omitempty"`
}

func (issue *Issue) jsonDetails() issueDetails {
	return issueDetails{
		AutodiscoveryError: issue.GetAutodiscoveryError(),
		SocketAccess:       issue.GetSocketAccess(),
		InvalidConfig:      issue.GetInvalidConfig(),
		UntypedDetails:     issue.GetUntypedDetails(),
	}
}

func (issue *Issue) MarshalJSON() ([]byte, error) {
	if issue == nil {
		return []byte("null"), nil
	}
	return json.Marshal(issueJSON{issueAlias: (*issueAlias)(issue), issueDetails: issue.jsonDetails()})
}

func (issue *Issue) UnmarshalJSON(data []byte) error {
	previous := issue.jsonDetails()
	fields := issueJSON{issueAlias: (*issueAlias)(issue), issueDetails: previous}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	// Omitted fields and in-place updates keep the original pointers.
	if fields.issueDetails == previous {
		return nil
	}
	// Among new cases prefer typed details in schema order, regardless of JSON key order.
	switch {
	case fields.AutodiscoveryError != nil && fields.AutodiscoveryError != previous.AutodiscoveryError:
		issue.Details = &Issue_AutodiscoveryError{AutodiscoveryError: fields.AutodiscoveryError}
	case fields.SocketAccess != nil && fields.SocketAccess != previous.SocketAccess:
		issue.Details = &Issue_SocketAccess{SocketAccess: fields.SocketAccess}
	case fields.InvalidConfig != nil && fields.InvalidConfig != previous.InvalidConfig:
		issue.Details = &Issue_InvalidConfig{InvalidConfig: fields.InvalidConfig}
	case fields.UntypedDetails != nil && fields.UntypedDetails != previous.UntypedDetails:
		issue.Details = &Issue_UntypedDetails{UntypedDetails: fields.UntypedDetails}
	default:
		issue.Details = nil
	}
	return nil
}
