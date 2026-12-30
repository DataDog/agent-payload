package healthplatform

import (
	"encoding/json"

	"google.golang.org/protobuf/types/known/structpb"
)

type issueAlias Issue

type issueJSON struct {
	*issueAlias
	// Shadow the generated oneof wrapper, which encoding/json cannot decode.
	Metadata json.RawMessage `json:",omitempty"`
	issueMetadata
}

type issueMetadata struct {
	AutodiscoveryError *AutodiscoveryError `json:"autodiscovery_error,omitempty"`
	SocketAccess       *SocketAccess       `json:"socket_access,omitempty"`
	InvalidConfig      *InvalidConfig      `json:"invalid_config,omitempty"`
	Attributes         *structpb.Struct    `json:"attributes,omitempty"`
}

func (issue *Issue) jsonMetadata() issueMetadata {
	return issueMetadata{
		AutodiscoveryError: issue.GetAutodiscoveryError(),
		SocketAccess:       issue.GetSocketAccess(),
		InvalidConfig:      issue.GetInvalidConfig(),
		Attributes:         issue.GetAttributes(),
	}
}

func (issue *Issue) MarshalJSON() ([]byte, error) {
	if issue == nil {
		return []byte("null"), nil
	}
	return json.Marshal(issueJSON{issueAlias: (*issueAlias)(issue), issueMetadata: issue.jsonMetadata()})
}

func (issue *Issue) UnmarshalJSON(data []byte) error {
	previous := issue.jsonMetadata()
	fields := issueJSON{issueAlias: (*issueAlias)(issue), issueMetadata: previous}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	// Omitted fields and in-place updates keep the original pointers.
	if fields.issueMetadata == previous {
		return nil
	}
	// Among new cases prefer typed cases in schema order, regardless of JSON key order.
	switch {
	case fields.AutodiscoveryError != nil && fields.AutodiscoveryError != previous.AutodiscoveryError:
		issue.Metadata = &Issue_AutodiscoveryError{AutodiscoveryError: fields.AutodiscoveryError}
	case fields.SocketAccess != nil && fields.SocketAccess != previous.SocketAccess:
		issue.Metadata = &Issue_SocketAccess{SocketAccess: fields.SocketAccess}
	case fields.InvalidConfig != nil && fields.InvalidConfig != previous.InvalidConfig:
		issue.Metadata = &Issue_InvalidConfig{InvalidConfig: fields.InvalidConfig}
	case fields.Attributes != nil && fields.Attributes != previous.Attributes:
		issue.Metadata = &Issue_Attributes{Attributes: fields.Attributes}
	default:
		issue.Metadata = nil
	}
	return nil
}
