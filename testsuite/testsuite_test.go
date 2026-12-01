package testsuite_test

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/circleci-functions/setup-cypress/testsuite"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	assert.NilError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	assert.NilError(t, os.WriteFile(path, []byte(content), 0o600))
}

// repo returns a git repository's root and a project directory inside it.
func repo(t *testing.T) (root, project string) {
	t.Helper()
	root = t.TempDir()
	assert.NilError(t, os.Mkdir(filepath.Join(root, ".git"), 0o750))
	project = filepath.Join(root, "apps", "web")
	assert.NilError(t, os.MkdirAll(project, 0o750))
	return root, project
}

const suites = `---
name: unit
discover: echo a
run: echo b
---
name: e2e
discover: echo a
run: echo b
`

func TestDefines(t *testing.T) {
	tests := map[string]struct {
		file    string // relative to the repository root
		content string
		suite   string
		want    bool
	}{
		"at the root":              {".circleci/test-suites.yml", suites, "e2e", true},
		"in the project":           {"apps/web/.circleci/test-suites.yml", suites, "e2e", true},
		"another suite":            {".circleci/test-suites.yml", suites, "smoke", false},
		"no file":                  {"", "", "e2e", false},
		"outside the repository":   {"../.circleci/test-suites.yml", suites, "e2e", false},
		"unparsable counts as yes": {".circleci/test-suites.yml", "name: [", "e2e", true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			root, project := repo(t)
			if tt.file != "" {
				write(t, filepath.Join(root, tt.file), tt.content)
			}
			assert.Check(t, cmp.Equal(testsuite.Defines(project, tt.suite), tt.want))
		})
	}
}

// fits returns a project laid out for the default Cypress suite.
func fits(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cypress", "e2e", "home.cy.js"), "")
	write(t, filepath.Join(dir, "node_modules", "cypress-circleci-reporter", "package.json"), "{}")
	return dir
}

func TestCheckDefaultCypress_Fits(t *testing.T) {
	dir := fits(t)
	write(t, filepath.Join(dir, "cypress", "e2e", ".hidden", "deep.cy.ts"), "")
	write(t, filepath.Join(dir, "node_modules", "pkg", "vendored.cy.js"), "")
	write(t, filepath.Join(dir, ".cache", "copied.cy.js"), "")

	fit, err := testsuite.CheckDefaultCypress(dir)
	assert.NilError(t, err)
	assert.Check(t, cmp.Len(fit.Outside, 0))
}

func TestCheckDefaultCypress_ReportsSpecsItWouldMiss(t *testing.T) {
	dir := fits(t)
	write(t, filepath.Join(dir, "e2e", "checkout.cy.js"), "")
	write(t, filepath.Join(dir, "src", "Button.cy.tsx"), "")

	fit, err := testsuite.CheckDefaultCypress(dir)
	assert.NilError(t, err)
	assert.Check(t, cmp.DeepEqual(fit.Outside, []string{
		filepath.Join("e2e", "checkout.cy.js"),
		filepath.Join("src", "Button.cy.tsx"),
	}))
}

func TestCheckDefaultCypress_NeedsSpecsWhereItLooks(t *testing.T) {
	tests := map[string]func(t *testing.T, dir string){
		"no cypress/e2e": func(t *testing.T, dir string) {
			assert.NilError(t, os.RemoveAll(filepath.Join(dir, "cypress")))
			write(t, filepath.Join(dir, "e2e", "home.cy.js"), "")
		},
		"other names": func(t *testing.T, dir string) {
			assert.NilError(t, os.Remove(filepath.Join(dir, "cypress", "e2e", "home.cy.js")))
			write(t, filepath.Join(dir, "cypress", "e2e", "home.spec.js"), "")
		},
	}
	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			dir := fits(t)
			setup(t, dir)

			_, err := testsuite.CheckDefaultCypress(dir)
			assert.Check(t, cmp.ErrorContains(err, "no *.cy.* specs under cypress/e2e"))
			assert.Check(t, cmp.ErrorContains(err, "circleci testsuite generate"))
		})
	}
}

func TestCheckDefaultCypress_NeedsTheReporter(t *testing.T) {
	dir := fits(t)
	assert.NilError(t, os.RemoveAll(filepath.Join(dir, "node_modules", "cypress-circleci-reporter")))

	_, err := testsuite.CheckDefaultCypress(dir)
	assert.Check(t, cmp.ErrorContains(err, "cypress-circleci-reporter is not installed in "+dir))
}
