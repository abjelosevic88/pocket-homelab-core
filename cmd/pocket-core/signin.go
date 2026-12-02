package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// signinKey is where Settings → Sign-in keeps its choices (internal/server/signin.go).
const signinKey = "signin"

// runSignin is the console's way to see and change how people sign in to Core, above all
// the way back in when password sign-in is off and the identity provider is down:
//
//	pocket-core signin                 what applies now
//	pocket-core signin passwords on    allow email + password again (restart Core)
//	pocket-core signin passwords off   only the identity provider (restart Core)
//
// Whoever runs it already holds the box's shell and database, so it asks for nothing more.
func runSignin(args []string) {
	_, log, st := mustLoad()
	defer st.Close()
	ctx := context.Background()

	raw, stored := st.KVGet(ctx, signinKey)
	v := map[string]any{}
	if stored && raw != "" {
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			log.Error("signin: stored settings unreadable", "err", err)
			os.Exit(1)
		}
	}
	str := func(k string) string { s, _ := v[k].(string); return s }
	enabled, _ := v["enabled"].(bool)
	passwords, _ := v["password_login"].(bool)

	if len(args) == 0 || args[0] == "status" {
		if !stored || raw == "" {
			fmt.Println("Sign-in follows the server's settings (SSO_*, PASSWORD_LOGIN); nothing set in Core → Settings → Sign-in.")
			return
		}
		fmt.Printf("Identity provider: %v (%s, %s)\nPassword sign-in: %v\n", enabled, str("name"), str("issuer"), passwords)
		return
	}
	if len(args) != 2 || args[0] != "passwords" || (args[1] != "on" && args[1] != "off") {
		fmt.Fprintln(os.Stderr, "usage: pocket-core signin [status | passwords on | passwords off]")
		os.Exit(2)
	}
	if !stored || raw == "" {
		fmt.Fprintln(os.Stderr, "Sign-in follows the server's settings here: set PASSWORD_LOGIN=true or false in Core's environment and restart it.")
		os.Exit(1)
	}
	want := args[1] == "on"
	if !want && !enabled {
		fmt.Fprintln(os.Stderr, "No identity provider is switched on: with passwords off nobody could sign in.")
		os.Exit(1)
	}
	if want == passwords {
		fmt.Printf("Password sign-in is already %s.\n", args[1])
		return
	}
	v["password_login"] = want
	out, _ := json.Marshal(v) // every other field (the sealed client secret included) as it was
	if err := st.KVPut(ctx, signinKey, string(out)); err != nil {
		log.Error("signin: save", "err", err)
		os.Exit(1)
	}
	log.Info("password sign-in changed from the console", "password_login", want)
	fmt.Printf("Password sign-in is now %s. Restart Core to apply it (docker restart pocket-core).\n", args[1])
}
