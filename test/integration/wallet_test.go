package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/likhitha-m/wallet/internal/api/handlers"
	"github.com/likhitha-m/wallet/internal/api/models"
	"github.com/likhitha-m/wallet/internal/api/repositories"
	"github.com/likhitha-m/wallet/internal/api/routes"
	"github.com/likhitha-m/wallet/internal/api/services"
	"github.com/likhitha-m/wallet/internal/api/types"
	"github.com/likhitha-m/wallet/internal/storage"
)

func openWallet(t *testing.T, path string) (http.Handler, func()) {
	t.Helper()
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	closeDB := func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(closeDB)
	return routes.New(handlers.NewWallet(services.NewWallet(repositories.NewWallet(db)))), closeDB
}

func newWallet(t *testing.T) http.Handler {
	t.Helper()
	h, _ := openWallet(t, filepath.Join(t.TempDir(), "wallet.db"))
	return h
}

func request(h http.Handler, method, path, body, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func expectStatus(t *testing.T, w *httptest.ResponseRecorder, status int) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d. Body: %s", w.Code, status, w.Body)
	}
}

func readJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func create(t *testing.T, h http.Handler) int64 {
	t.Helper()
	w := request(h, http.MethodPost, "/accounts", "", "")
	expectStatus(t, w, http.StatusCreated)
	a := readJSON[models.Account](t, w)
	if a.ID <= 0 || a.Balance != 0 {
		t.Fatalf("new account = %+v, want positive ID and zero balance", a)
	}
	return a.ID
}

func depositRequest(h http.Handler, id, amount int64, key string) *httptest.ResponseRecorder {
	return request(h, http.MethodPost, fmt.Sprintf("/accounts/%d/deposits", id),
		fmt.Sprintf(`{"amount_paise":%d}`, amount), key)
}

func transferRequest(h http.Handler, from, to, amount int64, key string) *httptest.ResponseRecorder {
	return request(h, http.MethodPost, "/transfers",
		fmt.Sprintf(`{"from_account_id":%d,"to_account_id":%d,"amount_paise":%d}`, from, to, amount), key)
}

func balance(t *testing.T, h http.Handler, id int64) int64 {
	t.Helper()
	w := request(h, http.MethodGet, fmt.Sprintf("/accounts/%d/balance", id), "", "")
	expectStatus(t, w, http.StatusOK)
	a := readJSON[models.Account](t, w)
	if a.ID != id {
		t.Fatalf("account ID = %d, want %d", a.ID, id)
	}
	return a.Balance
}

func expectBalances(t *testing.T, h http.Handler, from, to, wantFrom, wantTo int64) {
	t.Helper()
	gotFrom, gotTo := balance(t, h, from), balance(t, h, to)
	if gotFrom != wantFrom || gotTo != wantTo {
		t.Fatalf("balances = (%d, %d), want (%d, %d)", gotFrom, gotTo, wantFrom, wantTo)
	}
}

func TestTransfer(t *testing.T) {
	h := newWallet(t)
	from, to := create(t, h), create(t, h)
	expectStatus(t, depositRequest(h, from, 100, ""), http.StatusOK)

	w := transferRequest(h, from, to, 35, "")
	expectStatus(t, w, http.StatusOK)
	got := readJSON[types.TransferResponse](t, w)
	want := types.TransferResponse{
		From: models.Account{ID: from, Balance: 65},
		To:   models.Account{ID: to, Balance: 35},
	}
	if got != want {
		t.Fatalf("response = %+v, want %+v", got, want)
	}
	expectBalances(t, h, from, to, 65, 35)
}

func TestRefusedTransfer(t *testing.T) {
	h := newWallet(t)
	from, to := create(t, h), create(t, h)
	expectStatus(t, depositRequest(h, from, 20, ""), http.StatusOK)
	expectStatus(t, depositRequest(h, to, 5, ""), http.StatusOK)

	w := transferRequest(h, from, to, 21, "")
	expectStatus(t, w, http.StatusConflict)
	if got := readJSON[map[string]string](t, w)["error"]; got != "insufficient funds" {
		t.Fatalf("error = %q, want insufficient funds", got)
	}
	expectBalances(t, h, from, to, 20, 5)
}

func TestConcurrentTransfersConserveMoney(t *testing.T) {
	h := newWallet(t)
	from, to := create(t, h), create(t, h)
	const total int64 = 100
	expectStatus(t, depositRequest(h, from, total, ""), http.StatusOK)

	start := make(chan struct{})
	statuses := make(chan int, 20)
	for range cap(statuses) {
		go func() {
			<-start
			statuses <- transferRequest(h, from, to, 10, "").Code
		}()
	}
	close(start)

	counts := make(map[int]int)
	for range cap(statuses) {
		counts[<-statuses]++
	}
	if counts[http.StatusOK] != 10 || counts[http.StatusConflict] != 10 {
		t.Fatalf("response counts = %v, want ten successes and ten conflicts", counts)
	}
	gotFrom, gotTo := balance(t, h, from), balance(t, h, to)
	if gotFrom != 0 || gotTo != total {
		t.Fatalf("balances = (%d, %d), want (0, %d)", gotFrom, gotTo, total)
	}
}

func TestIdempotencyAndPersistenceAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wallet.db")
	h, closeDB := openWallet(t, path)

	created := request(h, http.MethodPost, "/accounts", "", "create-1")
	expectStatus(t, created, http.StatusCreated)
	from := readJSON[models.Account](t, created).ID
	to := create(t, h)

	deposited := depositRequest(h, from, 100, "deposit-1")
	expectStatus(t, deposited, http.StatusOK)

	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range cap(responses) {
		go func() {
			<-start
			responses <- transferRequest(h, from, to, 30, "transfer-1")
		}()
	}
	close(start)
	moved, replayed := <-responses, <-responses
	expectStatus(t, moved, http.StatusOK)
	expectReplay(t, moved, replayed)
	refused := transferRequest(h, from, to, 100, "refused-1")
	expectStatus(t, refused, http.StatusConflict)
	closeDB()

	h, _ = openWallet(t, path)
	expectBalances(t, h, from, to, 70, 30)
	expectReplay(t, created, request(h, http.MethodPost, "/accounts", "", "create-1"))
	expectReplay(t, deposited, depositRequest(h, from, 100, "deposit-1"))
	expectReplay(t, moved, transferRequest(h, from, to, 30, "transfer-1"))
	expectStatus(t, transferRequest(h, from, to, 31, "transfer-1"), http.StatusConflict)
	expectStatus(t, depositRequest(h, from, 30, "transfer-1"), http.StatusConflict)
	expectBalances(t, h, from, to, 70, 30)

	expectStatus(t, depositRequest(h, from, 100, ""), http.StatusOK)
	expectReplay(t, refused, transferRequest(h, from, to, 100, "refused-1"))
	expectBalances(t, h, from, to, 170, 30)
}

func expectReplay(t *testing.T, original, replay *httptest.ResponseRecorder) {
	t.Helper()
	expectStatus(t, replay, original.Code)
	if replay.Body.String() != original.Body.String() {
		t.Fatalf("replay = %s, want %s", replay.Body, original.Body)
	}
}
