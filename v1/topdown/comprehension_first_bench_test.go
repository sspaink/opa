// Copyright 2026 The OPA Authors.  All rights reserved.
// Use of this source code is governed by an Apache2
// license that can be found in the LICENSE file.

package topdown

import (
	"fmt"
	"testing"

	"github.com/open-policy-agent/opa/v1/ast"
	"github.com/open-policy-agent/opa/v1/storage"
	"github.com/open-policy-agent/opa/v1/storage/inmem"
)

// An array comprehension only read at [0] stops at its first element when early
// exit is enabled, so a match at the front costs the same whatever the size of
// the array. With early exit disabled, or a match at the end, every element is
// evaluated. See https://github.com/open-policy-agent/opa/issues/5170.
//
// BenchmarkComprehensionFirstOnly/n=100/match=first/early_exit=true-16         	  559183	      2122 ns/op	    3817 B/op	      67 allocs/op
// BenchmarkComprehensionFirstOnly/n=100/match=first/early_exit=false-16        	   67474	     17721 ns/op	    6182 B/op	     165 allocs/op
// BenchmarkComprehensionFirstOnly/n=100/match=last/early_exit=true-16          	   67062	     17924 ns/op	    6206 B/op	     166 allocs/op
// BenchmarkComprehensionFirstOnly/n=100/match=last/early_exit=false-16         	   66444	     18120 ns/op	    6182 B/op	     165 allocs/op
// BenchmarkComprehensionFirstOnly/n=1000/match=first/early_exit=true-16        	  542416	      2113 ns/op	    3817 B/op	      67 allocs/op
// BenchmarkComprehensionFirstOnly/n=1000/match=first/early_exit=false-16       	    6960	    178844 ns/op	   49086 B/op	    2526 allocs/op
// BenchmarkComprehensionFirstOnly/n=1000/match=last/early_exit=true-16         	    6966	    176484 ns/op	   49107 B/op	    2527 allocs/op
// BenchmarkComprehensionFirstOnly/n=1000/match=last/early_exit=false-16        	    6853	    178469 ns/op	   49085 B/op	    2526 allocs/op
// BenchmarkComprehensionFirstOnly/n=10000/match=first/early_exit=true-16       	  511026	      2445 ns/op	    3826 B/op	      67 allocs/op
// BenchmarkComprehensionFirstOnly/n=10000/match=first/early_exit=false-16      	     626	   1869417 ns/op	  665788 B/op	   38532 allocs/op
// BenchmarkComprehensionFirstOnly/n=10000/match=last/early_exit=true-16        	     634	   1864688 ns/op	  665777 B/op	   38533 allocs/op
// BenchmarkComprehensionFirstOnly/n=10000/match=last/early_exit=false-16       	     640	   1916842 ns/op	  665765 B/op	   38532 allocs/op
func BenchmarkComprehensionFirstOnly(b *testing.B) {
	compiler := ast.MustCompileModules(map[string]string{
		"test.rego": `package test

p := [x | some x in data.items; x == input.target][0]`,
	})
	query := ast.MustParseBody("data.test.p = x")

	for _, n := range []int{100, 1000, 10000} {
		items := make([]any, n)
		for i := range items {
			items[i] = i
		}
		store := inmem.NewFromObjectWithOpts(map[string]any{"items": items}, inmem.OptReturnASTValuesOnRead(true))

		for _, match := range []struct {
			name   string
			target int
		}{
			{"first", 0},
			{"last", n - 1},
		} {
			input := ast.ObjectTerm(ast.Item(ast.InternedTerm("target"), ast.InternedTerm(match.target)))

			for _, earlyExit := range []bool{true, false} {
				b.Run(fmt.Sprintf("n=%d/match=%s/early_exit=%t", n, match.name, earlyExit), func(b *testing.B) {
					ctx := b.Context()
					txn := storage.NewTransactionOrDie(ctx, store)
					defer store.Abort(ctx, txn)

					for b.Loop() {
						qrs, err := NewQuery(query).
							WithCompiler(compiler).
							WithStore(store).
							WithTransaction(txn).
							WithInput(input).
							WithEarlyExit(earlyExit).
							Run(ctx)
						if err != nil {
							b.Fatal(err)
						}
						if len(qrs) != 1 {
							b.Fatalf("expected one result, got %v", qrs)
						}
					}
				})
			}
		}
	}
}
