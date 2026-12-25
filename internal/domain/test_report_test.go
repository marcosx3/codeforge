package domain

import "testing"

func TestTestReportAllPassed(t *testing.T) {
	report := TestReport{
		Checks: []CheckResult{
			{Name: "go test", Status: CheckPassed},
			{Name: "go vet", Status: CheckPassed},
			{Name: "gofmt", Status: CheckPassed},
		},
	}

	if !report.AllPassed() {
		t.Fatal("expected report to be approved")
	}
}

func TestTestReportNotAllPassedWhenCheckFails(t *testing.T) {
	report := TestReport{
		Checks: []CheckResult{
			{Name: "go test", Status: CheckPassed},
			{Name: "go vet", Status: CheckFailed},
		},
	}

	if report.AllPassed() {
		t.Fatal("expected report not to be approved")
	}

	if !report.HasFailures() {
		t.Fatal("expected report to have failures")
	}
}

func TestTestReportNotAllPassedWhenCheckIsSkipped(t *testing.T) {
	report := TestReport{
		Checks: []CheckResult{
			{Name: "go test", Status: CheckPassed},
			{Name: "go vet", Status: CheckSkipped},
		},
	}

	if report.AllPassed() {
		t.Fatal("expected skipped check not to be considered passed")
	}

	if report.HasFailures() {
		t.Fatal("skipped check should not be considered a failure")
	}
}

func TestTestReportEmptyIsNotPassed(t *testing.T) {
	report := TestReport{}

	if report.AllPassed() {
		t.Fatal("empty report should not be considered passed")
	}

	if report.HasFailures() {
		t.Fatal("empty report should not have failures")
	}
}

func TestTestReportAllFailed(t *testing.T) {
	report := TestReport{
		Checks: []CheckResult{
			{Name: "go test", Status: CheckFailed},
			{Name: "go vet", Status: CheckFailed},
		},
	}

	if report.AllPassed() {
		t.Fatal("expected report not to be approved")
	}

	if !report.HasFailures() {
		t.Fatal("expected report to have failures")
	}
}
