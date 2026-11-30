package clitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

func TestRun_FailsWithoutSpecsWhereTheDefaultSuiteLooks(t *testing.T) {
	e := newEnv(t)
	assert.NilError(t, os.RemoveAll(filepath.Join(e.project, "cypress")))

	out, err := e.run(t, "--suite=e2e", "--working-directory="+e.project)
	assert.Check(t, err != nil, out)
	assert.Check(t, cmp.Contains(out, `suite "e2e" is not defined in .circleci/test-suites.yml`))
	assert.Check(t, cmp.Contains(out, "no *.cy.* specs under cypress/e2e"))
	assert.Check(t, cmp.Nil(e.testsuiteRun(t)))
}

func TestRun_FailsWithoutTheReporter(t *testing.T) {
	e := newEnv(t)
	assert.NilError(t, os.RemoveAll(filepath.Join(e.project, "node_modules", "cypress-circleci-reporter")))

	out, err := e.run(t, "--suite=e2e", "--working-directory="+e.project)
	assert.Check(t, err != nil, out)
	assert.Check(t, cmp.Contains(out, "cypress-circleci-reporter is not installed in "))
	assert.Check(t, cmp.Nil(e.testsuiteRun(t)))
}

func TestRun_WarnsOfSpecsTheDefaultSuiteSkips(t *testing.T) {
	e := newEnv(t)
	for i := range 7 {
		write(t, filepath.Join(e.project, "e2e", fmt.Sprintf("s%d.cy.js", i)))
	}

	out, err := e.run(t, "--suite=e2e", "--working-directory="+e.project)
	assert.NilError(t, err, out)
	assert.Check(t, cmp.Contains(out, "so 7 spec(s) will not run: "+filepath.Join("e2e", "s0.cy.js")))
	assert.Check(t, cmp.Contains(out, " and 2 more. Define the suite to run them."))
	assert.Check(t, e.testsuiteRun(t) != nil)
}

func TestRun_LeavesASuiteTheProjectDefinesAlone(t *testing.T) {
	e := newEnv(t)
	assert.NilError(t, os.RemoveAll(filepath.Join(e.project, "cypress")))
	assert.NilError(t, os.RemoveAll(filepath.Join(e.project, "node_modules", "cypress-circleci-reporter")))
	write(t, filepath.Join(e.project, "e2e", "home.cy.js"))
	assert.NilError(t, os.MkdirAll(filepath.Join(e.project, ".circleci"), 0o750))
	assert.NilError(t, os.WriteFile(filepath.Join(e.project, ".circleci", "test-suites.yml"),
		[]byte("---\nname: e2e\ndiscover: find ./e2e -name '*.cy.*'\nrun: npx cypress run --spec << test.atoms >>\n"), 0o600))

	out, err := e.run(t, "--suite=e2e", "--working-directory="+e.project)
	assert.NilError(t, err, out)
	assert.Check(t, !cmp.Contains(out, "warning")().Success(), out)
	assert.Check(t, e.testsuiteRun(t) != nil)
}

func write(t *testing.T, path string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	assert.NilError(t, os.WriteFile(path, nil, 0o600))
}
