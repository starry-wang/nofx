package api

import (
	"github.com/pquerna/otp/totp"
	"net/http/httptest"
	"nofx/auth"
	"nofx/store"
	"strings"
	"testing"
	"time"
)

func TestResearchReset(t *testing.T) {
	t.Setenv("STARRY_RESEARCH_ONLY", "1")
	st, e := store.New(t.TempDir() + "/test.db")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	s := NewServer(nil, st, nil, 8080)
	secret, e := auth.GenerateOTPSecret()
	if e != nil {
		t.Fatal(e)
	}
	h, e := auth.HashPassword("FixtureOld1!")
	if e != nil {
		t.Fatal(e)
	}
	u := store.User{ID: "fixture", Email: "fixture@example.org", OTPSecret: secret, OTPVerified: true, PasswordHash: h}
	if e = st.User().Create(&u); e != nil {
		t.Fatal(e)
	}
	send := func(code string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		s.router.ServeHTTP(w, httptest.NewRequest("POST", "/api/reset-password", strings.NewReader(`{"email":"fixture@example.org","new_password":"FixtureNew1!","otp_code":"`+code+`"}`)))
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	send("", 400)
	code, e := totp.GenerateCode(secret, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	send(code, 200)
	got, e := st.User().GetByEmail(u.Email)
	if e != nil || !auth.CheckPassword("FixtureNew1!", got.PasswordHash) || auth.CheckPassword("FixtureOld1!", got.PasswordHash) {
		t.Fatal("password update")
	}
	for i := 0; i < 4; i++ {
		send("", 400)
	}
	send("", 429)
}

func TestLegacyOTPLogin(t *testing.T) {
	t.Setenv("STARRY_RESEARCH_ONLY", "1")
	old := auth.JWTSecret
	defer func() { auth.JWTSecret = old }()
	auth.SetJWTSecret("testing-only-local-otp-session-fixture")
	st, e := store.New(t.TempDir() + "/legacy.db")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	s := NewServer(nil, st, nil, 8080)
	secret, e := auth.GenerateOTPSecret()
	if e != nil {
		t.Fatal(e)
	}
	h, e := auth.HashPassword("FixtureOld1!")
	if e != nil {
		t.Fatal(e)
	}
	u := store.User{ID: "fixture", Email: "fixture@example.org", OTPSecret: secret, OTPVerified: true, PasswordHash: h}
	if e = st.User().Create(&u); e != nil {
		t.Fatal(e)
	}
	send := func(code string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		s.router.ServeHTTP(w, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"fixture@example.org","password":"FixtureOld1!","otp_code":"`+code+`"}`)))
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	send("", 401)
	code, e := totp.GenerateCode(secret, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	send(code, 200)
}
