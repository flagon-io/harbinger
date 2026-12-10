package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/database"
	"github.com/flagon-io/harbinger/internal/servicetoken"
	"github.com/flagon-io/harbinger/services/identity"
)

const operatorsUsage = `usage:
  harbinger operators grant <email> --role <support|billing|admin> [--role ...] --reason "<why>" [--until 2027-06-30]
  harbinger operators revoke <email> --reason "<why>"
  harbinger operators list`

// roleFlags is --role, given once for each role.
type roleFlags []auth.OperatorRole

func (r *roleFlags) String() string { return fmt.Sprint(*r) }
func (r *roleFlags) Set(v string) error {
	*r = append(*r, auth.OperatorRole(strings.TrimSpace(v)))
	return nil
}

// runOperators is the install's operators made, changed, ended and listed beside the database
// (docs/engineering/operators.md#how-one-is-made): the way the first is made, and the way back in when every admin is
// locked out. Someone who can run it can already read the database, so it grants nothing they don't have. It prints an
// operator's ID and roles, never anything else about their account; list prints each one's ID, roles and end.
func runOperators(ctx context.Context, getenv func(string) string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(operatorsUsage)
	}
	verb, rest := args[0], args[1:]
	fs := flag.NewFlagSet("operators "+verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var rs roleFlags
	reason := fs.String("reason", "", "why")
	until := fs.String("until", "", "when it ends, as a date (2027-06-30) or a time (RFC 3339)")
	if verb == "grant" {
		fs.Var(&rs, "role", "a role: support, billing or admin")
	}
	var email string
	if verb != "list" {
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return errors.New(operatorsUsage)
		}
		email, rest = rest[0], rest[1:]
	}
	if err := fs.Parse(rest); err != nil || fs.NArg() != 0 {
		return errors.New(operatorsUsage)
	}
	end, err := endOf(*until)
	if err != nil {
		return err
	}
	env, err := config.LoadEnv(getenv)
	if err != nil {
		return err
	}
	ps, err := openPools(ctx, getenv, env, []string{"identity"}, false, database.Open)
	if err != nil {
		return err
	}
	defer ps.close()
	svc := newPlatformOn(ps, nil, identity.PwnedPasswords{}, servicetoken.Ephemeral()).identity
	switch verb {
	case "grant":
		op, err := svc.GrantOperator(ctx, email, rs, *reason, end, nil)
		if err != nil {
			return err
		}
		return printOperator(out, op)
	case "revoke":
		op, err := svc.RevokeOperator(ctx, email, *reason, nil)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "%s is no longer an operator; their console sessions are ended\n", op.UserID)
		return err
	case "list":
		ops, err := svc.Operators(ctx)
		if err != nil {
			return err
		}
		if len(ops) == 0 {
			_, err = fmt.Fprintln(out, "no operators")
			return err
		}
		for _, op := range ops {
			if err := printOperator(out, op); err != nil {
				return err
			}
		}
		return nil
	}
	return errors.New(operatorsUsage)
}

// printOperator writes an operator's ID, roles and end: nothing else of their account.
func printOperator(out io.Writer, op identity.Operator) error {
	names := make([]string, 0, len(op.Roles))
	for _, r := range op.Roles {
		names = append(names, string(r))
	}
	end := "no end"
	if op.ExpiresAt != nil {
		end = "until " + op.ExpiresAt.UTC().Format(time.RFC3339)
		if !op.ExpiresAt.After(time.Now()) {
			end = "ended " + op.ExpiresAt.UTC().Format(time.RFC3339)
		}
	}
	_, err := fmt.Fprintf(out, "%s: %s, %s\n", op.UserID, strings.Join(names, ", "), end)
	return err
}

// endOf reads --until: a date, its midnight in UTC, or a time in RFC 3339; empty for none.
func endOf(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return &t, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, errors.New("--until takes a date (2027-06-30) or a time in RFC 3339")
	}
	return &t, nil
}
