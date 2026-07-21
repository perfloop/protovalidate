// Copyright 2023-2026 Buf Technologies, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"testing"

	"github.com/bufbuild/protovalidate/tools/internal/gen/buf/validate"
	"github.com/bufbuild/protovalidate/tools/internal/gen/buf/validate/conformance/harness"
	"github.com/bufbuild/protovalidate/tools/protovalidate-conformance/internal/cases"
	"github.com/bufbuild/protovalidate/tools/protovalidate-conformance/internal/results"
	"github.com/bufbuild/protovalidate/tools/protovalidate-conformance/internal/suites"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	processResultsCaseName       = "case"
	processResultsBenchmarkSuite = "standard_rules/string"
)

func TestProcessResultsOutputSelection(t *testing.T) {
	t.Run("non-verbose success only updates the counter", func(t *testing.T) {
		suite, response := processResultsFixture(t, results.Success(true).ToProto())
		res := processResults(t, suite, response, &harness.ResultOptions{}, nil)

		requireCounts(t, res, 1, 0, 0)
		if got := len(res.Cases); got != 0 {
			t.Errorf("detail cases = %d, want 0", got)
		}
	})

	t.Run("verbose success retains detail", func(t *testing.T) {
		suite, response := processResultsFixture(t, results.Success(true).ToProto())
		res := processResults(t, suite, response, &harness.ResultOptions{Verbose: true}, nil)

		requireCounts(t, res, 1, 0, 0)
		requireDetail(t, res)
	})

	t.Run("non-verbose expected failure only updates the counter", func(t *testing.T) {
		suite, response := processResultsFixture(t, results.Success(false).ToProto())
		res := processResults(t, suite, response, &harness.ResultOptions{}, []string{processResultsCaseName})

		requireCounts(t, res, 0, 1, 0)
		if got := len(res.Cases); got != 0 {
			t.Errorf("detail cases = %d, want 0", got)
		}
	})

	t.Run("non-verbose unexpected failure retains detail", func(t *testing.T) {
		suite, response := processResultsFixture(t, results.Success(false).ToProto())
		res := processResults(t, suite, response, &harness.ResultOptions{}, nil)

		requireCounts(t, res, 0, 0, 1)
		requireDetail(t, res)
	})

	t.Run("hydrates expected field paths before comparison", func(t *testing.T) {
		suite, response := processResultsHydrationFixture(t)
		res := processResults(t, suite, response, &harness.ResultOptions{}, nil)

		requireCounts(t, res, 1, 0, 0)
		if got := len(res.Cases); got != 0 {
			t.Errorf("detail cases = %d, want 0", got)
		}
	})
}

func BenchmarkProcessResultsExpectedPasses(b *testing.B) {
	suite, response := benchmarkProcessResultsFixture(b)
	options := &harness.ResultOptions{}

	var (
		res *results.SuiteResults
		err error
	)
	b.ReportAllocs()
	for b.Loop() {
		res, err = suite.ProcessResults(
			processResultsBenchmarkSuite,
			nil,
			response,
			options,
			nil,
		)
	}
	if err != nil {
		b.Fatal(err)
	}
	if int(res.Successes) != len(suite) || res.ExpectedFailures != 0 || res.Failures != 0 {
		b.Fatalf(
			"result counts = successes:%d expected failures:%d failures:%d, want successes:%d expected failures:0 failures:0",
			res.Successes,
			res.ExpectedFailures,
			res.Failures,
			len(suite),
		)
	}
	if got := len(res.Cases); got != 0 {
		b.Fatalf("detail cases = %d, want 0", got)
	}
}

func processResults(t testing.TB, suite suites.Suite, response *harness.TestConformanceResponse, options *harness.ResultOptions, skipped []string) *results.SuiteResults {
	t.Helper()
	res, err := suite.ProcessResults("test", nil, response, options, skipped)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func processResultsFixture(t testing.TB, actual *harness.TestResult) (suites.Suite, *harness.TestConformanceResponse) {
	t.Helper()
	return suites.Suite{
			processResultsCaseName: {
				Message:  &structpb.Struct{},
				Expected: results.Success(true),
			},
		}, &harness.TestConformanceResponse{
			Results: map[string]*harness.TestResult{
				processResultsCaseName: actual,
			},
		}
}

func processResultsHydrationFixture(t testing.TB) (suites.Suite, *harness.TestConformanceResponse) {
	t.Helper()
	message := &structpb.Struct{}
	expected := results.Violations(&validate.Violation{
		Field: results.FieldPath("fields"),
	})
	actual, ok := proto.Clone(expected.ToProto()).(*harness.TestResult)
	if !ok {
		t.Fatal("cloned result has unexpected type")
	}
	if err := results.HydrateFieldPaths(message.ProtoReflect().Descriptor(), results.FromProto(actual)); err != nil {
		t.Fatal(err)
	}
	return suites.Suite{
			processResultsCaseName: {
				Message:  message,
				Expected: expected,
			},
		}, &harness.TestConformanceResponse{
			Results: map[string]*harness.TestResult{
				processResultsCaseName: actual,
			},
		}
}

func benchmarkProcessResultsFixture(b *testing.B) (suites.Suite, *harness.TestConformanceResponse) {
	b.Helper()
	allCases, ok := cases.GlobalSuites()[processResultsBenchmarkSuite]
	if !ok {
		b.Fatalf("suite %q not found", processResultsBenchmarkSuite)
	}
	suite := make(suites.Suite, len(allCases))
	response := &harness.TestConformanceResponse{
		Results: make(map[string]*harness.TestResult, len(allCases)),
	}
	for caseName, testCase := range allCases {
		if _, ok := testCase.Expected.ToProto().GetResult().(*harness.TestResult_Success); !ok {
			continue
		}
		actual, ok := proto.Clone(testCase.Expected.ToProto()).(*harness.TestResult)
		if !ok {
			b.Fatalf("cloned result for %q has unexpected type", caseName)
		}
		if err := results.HydrateFieldPaths(
			testCase.Message.ProtoReflect().Descriptor(),
			results.FromProto(actual),
		); err != nil {
			b.Fatalf("hydrating result for %q: %v", caseName, err)
		}
		suite[caseName] = testCase
		response.Results[caseName] = actual
	}
	if len(suite) == 0 {
		b.Fatal("benchmark suite has no expected-success cases")
	}
	return suite, response
}

func requireCounts(t testing.TB, res *results.SuiteResults, successes, expectedFailures, failures int32) {
	t.Helper()
	if res.Successes != successes || res.ExpectedFailures != expectedFailures || res.Failures != failures {
		t.Errorf(
			"result counts = successes:%d expected failures:%d failures:%d, want successes:%d expected failures:%d failures:%d",
			res.Successes,
			res.ExpectedFailures,
			res.Failures,
			successes,
			expectedFailures,
			failures,
		)
	}
}

func requireDetail(t testing.TB, res *results.SuiteResults) {
	t.Helper()
	if got := len(res.Cases); got != 1 {
		t.Fatalf("detail cases = %d, want 1", got)
	}
	got := res.Cases[0]
	if got.GetName() != processResultsCaseName {
		t.Errorf("detail case name = %q, want %q", got.GetName(), processResultsCaseName)
	}
	if got.GetInput() == nil || got.GetWanted() == nil || got.GetGot() == nil {
		t.Error("detail case is missing input, wanted result, or got result")
	}
}
