package fwprovider

import "testing"

func TestOrgConfigValueRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		valueType, raw string
		wantErr        bool
	}{
		{"bool", "false", false},
		{"bool", "true", false},
		{"bool", "False", true},
		{"int", "30", false},
		{"int", "030", true},
		{"string", "anything goes", false},
		{"list<string>", `["a@example.com","b@example.com"]`, false},
		{"list<string>", `["a@example.com", "b@example.com"]`, true},
		{"bool", "false true", true},
	} {
		value, err := decodeOrgConfigValue(tc.valueType, tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s %q: expected an error, got value %v", tc.valueType, tc.raw, value)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %q: unexpected error: %v", tc.valueType, tc.raw, err)
			continue
		}
		encoded, err := encodeOrgConfigValue(tc.valueType, value)
		if err != nil || encoded != tc.raw {
			t.Errorf("%s %q: read back as %q (err %v)", tc.valueType, tc.raw, encoded, err)
		}
	}
}
