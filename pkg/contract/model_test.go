package contract

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"picotera/pkg/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestModelViewReasoningEfforts(t *testing.T) {
	cases := []struct {
		name    string
		efforts []string
	}{
		{name: "unknown", efforts: nil},
		{name: "unsupported", efforts: []string{}},
		{name: "supported", efforts: []string{"low", "high"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			view, err := ToModelView(&db.Model{Name: "m", ReasoningEfforts: c.efforts})
			if err != nil {
				t.Fatal(err)
			}
			if (view.ReasoningEfforts == nil) != (c.efforts == nil) {
				t.Fatalf("ToModelView ReasoningEfforts = %v, want nil-ness of %v", view.ReasoningEfforts, c.efforts)
			}
			if view.ReasoningEfforts != nil && !slices.Equal(*view.ReasoningEfforts, c.efforts) {
				t.Fatalf("ToModelView ReasoningEfforts = %v, want %v", *view.ReasoningEfforts, c.efforts)
			}
			params, err := FromModelView(view)
			if err != nil {
				t.Fatal(err)
			}
			if (params.ReasoningEfforts == nil) != (c.efforts == nil) || !slices.Equal(params.ReasoningEfforts, c.efforts) {
				t.Fatalf("FromModelView ReasoningEfforts = %#v, want %#v", params.ReasoningEfforts, c.efforts)
			}
		})
	}
}

func TestModelViewDefaultReasoningEffort(t *testing.T) {
	for _, v := range []pgtype.Text{{}, {String: "high", Valid: true}} {
		view, err := ToModelView(&db.Model{Name: "m", DefaultReasoningEffort: v})
		if err != nil {
			t.Fatal(err)
		}
		if (view.DefaultReasoningEffort != nil) != v.Valid || (v.Valid && *view.DefaultReasoningEffort != v.String) {
			t.Fatalf("ToModelView DefaultReasoningEffort = %v, want %v", view.DefaultReasoningEffort, v)
		}
		params, err := FromModelView(view)
		if err != nil {
			t.Fatal(err)
		}
		if params.DefaultReasoningEffort != v {
			t.Fatalf("FromModelView DefaultReasoningEffort = %v, want %v", params.DefaultReasoningEffort, v)
		}
	}
}

func TestModelViewReasoningEffortsJSON(t *testing.T) {
	unknown, err := json.Marshal(ModelView{Name: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unknown), "reasoningEfforts") {
		t.Fatalf("unknown reasoningEfforts serialized: %s", unknown)
	}
	unsupported, err := json.Marshal(ModelView{Name: "m", ModelMetadata: ModelMetadata{ReasoningEfforts: &[]string{}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unsupported), `"reasoningEfforts":[]`) {
		t.Fatalf("empty reasoningEfforts not serialized as []: %s", unsupported)
	}
}
