/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package outside

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Connect connects this machine as c's account and stores it. secret is the
// account's one-time code when coded, else its token. The store is tried first,
// as a code works once. No error holds the secret or the token.
func Connect(ctx context.Context, hosts Hosts, store Store, c Connection, secret string, coded bool) error {
	secret = strings.TrimSpace(secret)
	if secret == "" || strings.ContainsFunc(secret, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return errors.New("nothing was typed, or more than one word; copy it again, whole")
	}
	if err := store.Check(); err != nil {
		return fmt.Errorf("nothing was sent, as the connection couldn't be kept: %w", err)
	}
	var err error
	if coded {
		err = c.useCode(ctx, hosts, secret)
	} else {
		c.Token = secret
		err = c.checkToken(ctx, hosts)
	}
	if err != nil {
		return without(err, secret, c.Token)
	}
	if err := store.Put(c); err != nil {
		// The host has the token and nobody does here: only a new code ends it.
		return fmt.Errorf("connected, and then the connection couldn't be kept: %w; make a new code and connect again",
			without(err, secret, c.Token))
	}
	return nil
}

// useCode turns code into the account's token.
func (c *Connection) useCode(ctx context.Context, hosts Hosts, code string) error {
	exchange, err := hosts.CodeExchange(c.config(""))
	if err != nil {
		return err
	}
	creds, err := exchange.ConnectWithCode(ctx, c.Account, code)
	if err != nil {
		return err
	}
	c.Token = creds.Token
	return nil
}

// checkToken refuses a token of another account: the offers to c's account
// would be read, and none answered.
func (c *Connection) checkToken(ctx context.Context, hosts Hosts) error {
	host, err := hosts.GitHost(c.config(c.Account))
	if err != nil {
		return err
	}
	login, err := host.Login(ctx)
	if err != nil {
		return fmt.Errorf("the Git host doesn't say whose token this is: %w", err)
	}
	if !strings.EqualFold(login, c.Account) {
		return fmt.Errorf("the token is of the account %s, not of %s; nothing was kept", login, c.Account)
	}
	return nil
}

// without is err, or another when it says one of the secrets.
func without(err error, secrets ...string) error {
	for _, s := range secrets {
		if s != "" && strings.Contains(err.Error(), s) {
			return errors.New("the Git host refused it, and its answer repeats what was typed, so it isn't shown")
		}
	}
	return err
}
