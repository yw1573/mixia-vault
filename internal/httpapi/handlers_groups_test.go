package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/yw1573/mixia-vault/internal/users"
)

type groupBody struct {
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	ParentUUID string `json:"parentUuid"`
	Notes      string `json:"notes"`
	IconID     int64  `json:"iconId"`
	CreatedAt  string `json:"createdAt"`
}

type groupListBody struct {
	Groups []groupBody `json:"groups"`
}

type deleteGroupsBody struct {
	Groups  int `json:"groups"`
	Entries int `json:"entries"`
}

func createGroup(t *testing.T, h *testHTTP, userID, token, name, parentUUID string) groupBody {
	t.Helper()
	body := map[string]any{"name": name}
	if parentUUID != "" {
		body["parentUuid"] = parentUUID
	}
	rec := h.do(t, http.MethodPost, "/api/v1/groups", body, userID, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("create group status=%d body=%s", rec.Code, rec.Body.String())
	}
	var g groupBody
	if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil {
		t.Fatalf("decode group: %v", err)
	}
	return g
}

func decodeErrorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	return body.Error.Code
}

func TestGroupsAPI(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

	g := createGroup(t, ts, "u1", token, "Work", "")
	if g.UUID == "" || g.Name != "Work" {
		t.Fatalf("group = %+v", g)
	}

	rec := ts.do(t, http.MethodGet, "/api/v1/groups", nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var list groupListBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	found := false
	for _, got := range list.Groups {
		if got.UUID == g.UUID {
			found = true
			if got.Name != "Work" || got.ParentUUID != "" {
				t.Fatalf("listed group = %+v", got)
			}
		}
	}
	if !found {
		t.Fatalf("created group missing from %+v", list.Groups)
	}

	rec = ts.do(t, http.MethodPatch, "/api/v1/groups/"+g.UUID, map[string]any{"name": "Office"}, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch status=%d body=%s", rec.Code, rec.Body.String())
	}
	var patched groupBody
	if err := json.Unmarshal(rec.Body.Bytes(), &patched); err != nil {
		t.Fatalf("decode patched: %v", err)
	}
	if patched.Name != "Office" || patched.UUID != g.UUID {
		t.Fatalf("patched = %+v", patched)
	}

	rec = ts.do(t, http.MethodDelete, "/api/v1/groups/"+g.UUID, nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	var deleted deleteGroupsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &deleted); err != nil {
		t.Fatalf("decode delete: %v", err)
	}
	if deleted.Groups != 1 || deleted.Entries != 0 {
		t.Fatalf("deleted = %+v", deleted)
	}
}

func TestGroupsAPINestedTreeAndCounts(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

	parent := createGroup(t, ts, "u1", token, "Work", "")
	child := createGroup(t, ts, "u1", token, "Dev", parent.UUID)
	if child.ParentUUID != parent.UUID {
		t.Fatalf("child = %+v", child)
	}

	rec := ts.do(t, http.MethodDelete, "/api/v1/groups/"+parent.UUID, nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	var deleted deleteGroupsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &deleted); err != nil {
		t.Fatalf("decode delete: %v", err)
	}
	if deleted.Groups != 2 {
		t.Fatalf("deleted groups = %d", deleted.Groups)
	}
}

func TestGroupsAPILocked(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	unknown := "/api/v1/groups/00112233445566778899aabbccddeeff"

	cases := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/groups", nil},
		{http.MethodPost, "/api/v1/groups", map[string]any{"name": "Work"}},
		{http.MethodPatch, unknown, map[string]any{"name": "Office"}},
		{http.MethodDelete, unknown, nil},
	}
	for _, tc := range cases {
		rec := ts.do(t, tc.method, tc.path, tc.body, "u1", token)
		if rec.Code != http.StatusLocked {
			t.Fatalf("%s %s status=%d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		if code := decodeErrorCode(t, rec); code != "E_VAULT_LOCKED" {
			t.Fatalf("%s %s code=%q", tc.method, tc.path, code)
		}
	}
}

func TestGroupCreateValidation(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	unknownParent := "00112233445566778899aabbccddeeff"

	cases := []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"empty name", map[string]any{"name": ""}, http.StatusBadRequest, "E_VALIDATION"},
		{"blank name", map[string]any{"name": "   "}, http.StatusBadRequest, "E_VALIDATION"},
		{"malformed parent", map[string]any{"name": "Work", "parentUuid": "zz"}, http.StatusNotFound, "E_NOT_FOUND"},
		{"unknown parent", map[string]any{"name": "Work", "parentUuid": unknownParent}, http.StatusNotFound, "E_NOT_FOUND"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := ts.do(t, http.MethodPost, "/api/v1/groups", tc.body, "u1", token)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if code := decodeErrorCode(t, rec); code != tc.code {
				t.Fatalf("code=%q", code)
			}
		})
	}

	rec := ts.doRaw(t, http.MethodPost, "/api/v1/groups", []byte("{"), "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed json status=%d body=%s", rec.Code, rec.Body.String())
	}
	if code := decodeErrorCode(t, rec); code != "E_VALIDATION" {
		t.Fatalf("malformed json code=%q", code)
	}
}

func TestGroupUpdateValidationAndNotFound(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)
	g := createGroup(t, ts, "u1", token, "Work", "")
	unknown := "/api/v1/groups/00112233445566778899aabbccddeeff"

	rec := ts.do(t, http.MethodPatch, "/api/v1/groups/"+g.UUID, map[string]any{"name": ""}, "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty name status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = ts.doRaw(t, http.MethodPatch, "/api/v1/groups/"+g.UUID, []byte("{"), "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed json status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{unknown, "/api/v1/groups/not-a-uuid"} {
		rec = ts.do(t, http.MethodPatch, path, map[string]any{"name": "X"}, "u1", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("patch %s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		if code := decodeErrorCode(t, rec); code != "E_NOT_FOUND" {
			t.Fatalf("patch %s code=%q", path, code)
		}
	}
	for _, path := range []string{unknown, "/api/v1/groups/not-a-uuid"} {
		rec = ts.do(t, http.MethodDelete, path, nil, "u1", token)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("delete %s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		if code := decodeErrorCode(t, rec); code != "E_NOT_FOUND" {
			t.Fatalf("delete %s code=%q", path, code)
		}
	}
}

func TestGroupDeleteRootRejected(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

	rec := ts.do(t, http.MethodGet, "/api/v1/groups", nil, "u1", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var list groupListBody
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Groups) == 0 {
		t.Fatal("empty group list")
	}
	root := list.Groups[0]

	rec = ts.do(t, http.MethodDelete, "/api/v1/groups/"+root.UUID, nil, "u1", token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("delete root status=%d body=%s", rec.Code, rec.Body.String())
	}
	if code := decodeErrorCode(t, rec); code != "E_VALIDATION" {
		t.Fatalf("code=%q", code)
	}
}

func TestGroupCreateConflictMapsTo409(t *testing.T) {
	ts := newTestHTTP(t)
	token := ts.context(t, "u1")
	createVault(t, ts, "u1", token)

	path, err := users.VaultPath(ts.s.cfg.DataDir, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external change"), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := ts.do(t, http.MethodPost, "/api/v1/groups", map[string]any{"name": "Work"}, "u1", token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if code := decodeErrorCode(t, rec); code != "E_CONFLICT" {
		t.Fatalf("code=%q", code)
	}
}
